#include "project_b/engine/browser/certificates.h"

#include <memory>
#include <utility>
#include <vector>

#include "base/functional/bind.h"
#include "base/json/json_writer.h"
#include "base/memory/ref_counted.h"
#include "base/no_destructor.h"
#include "base/strings/string_number_conversions.h"
#include "base/task/single_thread_task_runner.h"
#include "base/time/default_clock.h"
#include "base/time/default_tick_clock.h"
#include "base/time/time.h"
#include "base/values.h"
#include "components/network_time/network_time_tracker.h"
#include "components/prefs/in_memory_pref_store.h"
#include "components/prefs/pref_registry_simple.h"
#include "components/prefs/pref_service.h"
#include "components/prefs/pref_service_factory.h"
#include "components/ssl_errors/error_classification.h"
#include "components/ssl_errors/error_info.h"
#include "content/public/browser/browser_context.h"
#include "content/public/browser/storage_partition.h"
#include "net/base/net_errors.h"
#include "net/cert/x509_certificate.h"
#include "net/ssl/ssl_info.h"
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

// The clock check's own prefs and tracker, made on the first date error and kept, in
// memory: what the network said of the time is asked again after a restart.
struct Clock {
  std::unique_ptr<PrefService> prefs;
  std::unique_ptr<network_time::NetworkTimeTracker> tracker;
};

Clock& TheClock() {
  static base::NoDestructor<Clock> clock;
  return *clock;
}

network_time::NetworkTimeTracker* Tracker(content::BrowserContext* context) {
  Clock& c = TheClock();
  if (!c.tracker && context) {
    auto registry = base::MakeRefCounted<PrefRegistrySimple>();
    network_time::NetworkTimeTracker::RegisterPrefs(registry.get());
    PrefServiceFactory factory;
    factory.set_user_prefs(base::MakeRefCounted<InMemoryPrefStore>());
    c.prefs = factory.Create(registry);
    c.tracker = std::make_unique<network_time::NetworkTimeTracker>(
        std::make_unique<base::DefaultClock>(),
        std::make_unique<base::DefaultTickClock>(), c.prefs.get(),
        context->GetDefaultStoragePartition()
            ->GetURLLoaderFactoryForBrowserProcess(),
        network_time::NetworkTimeTracker::FETCHES_ON_DEMAND_ONLY);
  }
  return c.tracker.get();
}

// done, run by whichever comes first: the time's answer or the wait's end.
class Once : public base::RefCounted<Once> {
 public:
  explicit Once(base::OnceClosure done) : done_(std::move(done)) {}
  void Run() {
    if (done_) {
      std::move(done_).Run();
    }
  }

 private:
  friend class base::RefCounted<Once>;
  ~Once() = default;
  base::OnceClosure done_;
};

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
      network_time::NetworkTimeTracker* tracker = Tracker(nullptr);
      if (tracker) {
        switch (ssl_errors::GetClockState(now, tracker)) {
          case ssl_errors::CLOCK_STATE_PAST:
            return "clock-behind";
          case ssl_errors::CLOCK_STATE_FUTURE:
            return "clock-ahead";
          default:
            break;
        }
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

void WhenClockKnown(content::BrowserContext* context, base::OnceClosure done) {
  network_time::NetworkTimeTracker* tracker = Tracker(context);
  auto once = base::MakeRefCounted<Once>(std::move(done));
  if (!tracker || !tracker->StartTimeFetch(base::BindOnce(&Once::Run, once))) {
    once->Run();
    return;
  }
  base::SingleThreadTaskRunner::GetCurrentDefault()->PostDelayedTask(
      FROM_HERE, base::BindOnce(&Once::Run, once), base::Seconds(3));
}

}  // namespace project_b
