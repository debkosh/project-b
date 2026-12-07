#include "project_b/engine/browser/certificates.h"

#include <memory>
#include <utility>
#include <vector>

#include "base/json/json_writer.h"
#include "base/memory/ref_counted.h"
#include "base/no_destructor.h"
#include "base/strings/string_number_conversions.h"
#include "base/time/default_clock.h"
#include "base/time/default_tick_clock.h"
#include "base/time/time.h"
#include "base/values.h"
#include "components/network_time/network_time_pref_names.h"
#include "components/network_time/network_time_tracker.h"
#include "components/prefs/in_memory_pref_store.h"
#include "components/prefs/pref_registry_simple.h"
#include "components/prefs/pref_service.h"
#include "components/prefs/pref_service_factory.h"
#include "components/ssl_errors/error_classification.h"
#include "components/ssl_errors/error_info.h"
#include "net/base/net_errors.h"
#include "net/cert/x509_certificate.h"
#include "net/ssl/ssl_info.h"
#include "services/network/public/cpp/shared_url_loader_factory.h"
#include "third_party/boringssl/src/include/openssl/pool.h"
#include "url/gurl.h"

namespace project_b {

namespace {

// The longest chain we describe: a site's own, its intermediates and a root.
constexpr size_t kMaxChain = 6;
// The most DNS names we list of one certificate; a CDN's can have hundreds.
constexpr size_t kMaxNames = 50;

base::DictValue Describe(CRYPTO_BUFFER* buffer) {
  base::DictValue d;
  scoped_refptr<net::X509Certificate> cert =
      net::X509Certificate::CreateFromBuffer(bssl::UpRef(buffer), {});
  const net::SHA256HashValue sha =
      net::X509Certificate::CalculateFingerprint256(buffer);
  d.Set("sha256", base::HexEncode(sha));
  if (!cert) {
    return d;
  }
  d.Set("subject", cert->subject().GetDisplayName());
  if (!cert->subject().organization_names.empty()) {
    d.Set("subjectOrg", cert->subject().organization_names[0]);
  }
  d.Set("issuer", cert->issuer().GetDisplayName());
  if (!cert->issuer().organization_names.empty()) {
    d.Set("issuerOrg", cert->issuer().organization_names[0]);
  }
  d.Set("notBefore",
        static_cast<double>(cert->valid_start().InSecondsFSinceUnixEpoch()));
  d.Set("notAfter",
        static_cast<double>(cert->valid_expiry().InSecondsFSinceUnixEpoch()));
  d.Set("serial", base::HexEncode(cert->serial_number()));
  size_t bits = 0;
  net::X509Certificate::PublicKeyType type =
      net::X509Certificate::kPublicKeyTypeUnknown;
  net::X509Certificate::GetPublicKeyInfo(buffer, &bits, &type);
  switch (type) {
    case net::X509Certificate::kPublicKeyTypeRSA:
      d.Set("key", "rsa");
      break;
    case net::X509Certificate::kPublicKeyTypeECDSA:
      d.Set("key", "ecdsa");
      break;
    default:
      break;
  }
  if (bits) {
    d.Set("keyBits", static_cast<int>(bits));
  }
  std::vector<std::string> dns_names;
  std::vector<std::string> ip_addrs;
  cert->GetSubjectAltName(&dns_names, &ip_addrs);
  base::ListValue names;
  for (const std::string& n : dns_names) {
    if (names.size() == kMaxNames) {
      break;
    }
    names.Append(n);
  }
  d.Set("names", std::move(names));
  return d;
}

// The clock check's tracker: Chromium's own, with in-memory prefs, made on the first date
// error and kept. It never asks the network for the time: it has no URL loader, it is never
// asked to fetch, and its pref for queries is off. So it never knows the network's time,
// and GetClockState judges this device's clock by the build's date alone, as Chrome does
// when its time service can't be reached: more than 2 days before it is behind, more than
// a year after it ahead (docs/cert-error-page.md). Asking Google's time service, as Chrome
// does, would tell it this person had a certificate date error, over plain http.
network_time::NetworkTimeTracker* Tracker() {
  struct Clock {
    std::unique_ptr<PrefService> prefs;
    std::unique_ptr<network_time::NetworkTimeTracker> tracker;
  };
  static base::NoDestructor<Clock> clock;
  Clock& c = *clock;
  if (!c.tracker) {
    auto registry = base::MakeRefCounted<PrefRegistrySimple>();
    network_time::NetworkTimeTracker::RegisterPrefs(registry.get());
    PrefServiceFactory factory;
    factory.set_user_prefs(base::MakeRefCounted<InMemoryPrefStore>());
    c.prefs = factory.Create(registry);
    c.prefs->SetBoolean(network_time::prefs::kNetworkTimeQueriesEnabled, false);
    c.tracker = std::make_unique<network_time::NetworkTimeTracker>(
        std::make_unique<base::DefaultClock>(),
        std::make_unique<base::DefaultTickClock>(), c.prefs.get(), nullptr,
        network_time::NetworkTimeTracker::FETCHES_ON_DEMAND_ONLY);
  }
  return c.tracker.get();
}

}  // namespace

std::string CertificateChainJSON(const net::X509Certificate* chain) {
  if (!chain) {
    return "";
  }
  base::ListValue list;
  for (const bssl::UniquePtr<CRYPTO_BUFFER>& buffer : chain->cert_buffers()) {
    if (list.size() == kMaxChain) {
      break;
    }
    list.Append(Describe(buffer.get()));
  }
  return base::WriteJson(list).value_or("");
}

std::string CertificateErrorReason(int cert_error,
                                   const net::SSLInfo& ssl_info,
                                   const GURL& request_url,
                                   std::string* other_host) {
  other_host->clear();
  const net::X509Certificate* cert =
      ssl_info.cert ? ssl_info.cert.get() : ssl_info.unverified_cert.get();
  switch (ssl_errors::ErrorInfo::NetErrorToErrorType(cert_error)) {
    case ssl_errors::ErrorInfo::CERT_DATE_INVALID: {
      const base::Time now = base::Time::NowFromSystemTime();
      switch (ssl_errors::GetClockState(now, Tracker())) {
        case ssl_errors::CLOCK_STATE_PAST:
          return "clock-behind";
        case ssl_errors::CLOCK_STATE_FUTURE:
          return "clock-ahead";
        default:
          break;
      }
      return cert && now < cert->valid_start() ? "not-yet-valid" : "expired";
    }
    case ssl_errors::ErrorInfo::CERT_COMMON_NAME_INVALID: {
      if (cert) {
        std::vector<std::string> dns_names;
        std::vector<std::string> ip_addrs;
        cert->GetSubjectAltName(&dns_names, &ip_addrs);
        ssl_errors::GetWWWSubDomainMatch(request_url, dns_names, other_host);
      }
      return "wrong-host";
    }
    case ssl_errors::ErrorInfo::CERT_AUTHORITY_INVALID:
      return "untrusted";
    case ssl_errors::ErrorInfo::CERT_REVOKED:
      return "revoked";
    case ssl_errors::ErrorInfo::CERT_WEAK_SIGNATURE_ALGORITHM:
    case ssl_errors::ErrorInfo::CERT_WEAK_KEY:
    case ssl_errors::ErrorInfo::CERT_VALIDITY_TOO_LONG:
      return "weak";
    case ssl_errors::ErrorInfo::CERT_KNOWN_INTERCEPTION_BLOCKED:
      return "interception";
    default:
      return "invalid";
  }
}

}  // namespace project_b
