#ifndef PROJECT_B_ENGINE_BROWSER_CERTIFICATES_H_
#define PROJECT_B_ENGINE_BROWSER_CERTIFICATES_H_

#include <string>

#include "base/functional/callback_forward.h"

class GURL;

namespace content {
class BrowserContext;
}

namespace net {
class SSLInfo;
class X509Certificate;
}  // namespace net

namespace project_b {

// A certificate chain in our terms, for Go (docs/cert-error-page.md): a JSON list, the
// site's own certificate first, each {subject, subjectOrg, issuer, issuerOrg, notBefore,
// notAfter (Unix seconds), serial, sha256 (hex), key, names (its DNS names)}. "" for none.
std::string CertificateChainJSON(const net::X509Certificate* chain);

// Why a certificate failed, by Chromium's classification (components/ssl_errors): "expired",
// "not-yet-valid", "clock-behind", "clock-ahead", "untrusted", "wrong-host", "revoked",
// "weak", "interception" or "invalid". For "wrong-host", other_host is the www. name (or
// the name without it) the certificate is for, when it is one, else "".
std::string CertificateErrorReason(int cert_error,
                                   const net::SSLInfo& ssl_info,
                                   const GURL& request_url,
                                   std::string* other_host);

// Runs done once this device's clock can be checked against the network's time: at once
// when it can be already or the time can't be asked for, else when the answer comes, or
// after 3 seconds, as Chrome waits (ssl_error_handler.cc). One request to Google's time
// service, only on a date error.
void WhenClockKnown(content::BrowserContext* context, base::OnceClosure done);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_CERTIFICATES_H_
