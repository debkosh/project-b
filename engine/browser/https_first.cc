#include "project_b/engine/browser/https_first.h"

#include <map>
#include <string>
#include <utility>

#include "base/functional/bind.h"
#include "base/strings/stringprintf.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/storage_partition.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_user_data.h"
#include "mojo/public/cpp/bindings/callback_helpers.h"
#include "mojo/public/cpp/bindings/pending_receiver.h"
#include "mojo/public/cpp/bindings/pending_remote.h"
#include "net/base/net_errors.h"
#include "net/base/url_util.h"
#include "net/http/http_response_headers.h"
#include "net/http/http_status_code.h"
#include "net/http/http_util.h"
#include "net/url_request/redirect_info.h"
#include "project_b/engine/browser/certificates.h"
#include "services/network/public/cpp/url_loader_completion_status.h"
#include "services/network/public/mojom/network_context.mojom.h"
#include "services/network/public/mojom/url_response_head.mojom.h"
#include "url/url_constants.h"

namespace project_b {
namespace https_first {
namespace {

// A tab's tries, by navigation.
class Tries : public content::WebContentsUserData<Tries> {
 public:
  ~Tries() override = default;
  std::map<int64_t, Try> by_nav;

 private:
  explicit Tries(content::WebContents* contents)
      : content::WebContentsUserData<Tries>(*contents) {}
  friend class content::WebContentsUserData<Tries>;
  WEB_CONTENTS_USER_DATA_KEY_DECL();
};

WEB_CONTENTS_USER_DATA_KEY_IMPL(Tries);

// An artificial 307 to new_url, as Chrome's SetupRedirect makes one: response_head
// becomes its response, and the redirect's info comes back.
net::RedirectInfo SetupRedirect(const network::ResourceRequest& request,
                                const GURL& new_url,
                                network::mojom::URLResponseHead* response_head) {
  response_head->encoded_data_length = 0;
  response_head->request_start = base::TimeTicks::Now();
  response_head->response_start = response_head->request_start;
  std::string header_string = base::StringPrintf(
      "HTTP/1.1 %i Temporary Redirect\n"
      "Location: %s\n"
      "Non-Authoritative-Reason: HttpsUpgrades\n",
      net::HTTP_TEMPORARY_REDIRECT, new_url.spec().c_str());
  response_head->headers = base::MakeRefCounted<net::HttpResponseHeaders>(
      net::HttpUtil::AssembleRawHeaders(header_string));
  return net::RedirectInfo::ComputeRedirectInfo(
      request.method, request.url, request.site_for_cookies,
      request.update_first_party_url_on_redirect
          ? net::RedirectInfo::FirstPartyURLPolicy::UPDATE_URL_ON_REDIRECT
          : net::RedirectInfo::FirstPartyURLPolicy::NEVER_CHANGE_URL,
      request.referrer_policy, request.referrer.spec(),
      request.request_initiator, net::HTTP_TEMPORARY_REDIRECT, new_url,
      /*referrer_policy_header=*/std::nullopt,
      /*insecure_scheme_was_upgraded=*/false);
}

// An address Chromium's HTTPS-Upgrades leaves as asked: the machine itself, a name no
// public certificate can have or of one label, and an address with a port of its own. Go
// asks the same of its own (core/httpsfirst); this is Chromium's own word on it.
bool Exempt(const GURL& url) {
  return net::IsLocalhost(url) || net::IsHostnameNonUnique(url.GetHost()) ||
         net::GetSuperdomain(url.GetHost()).empty() || url.has_port();
}

// A failure that is the network's, not the site's: its error page shows, as Chrome shows
// it with its warning on, rather than taking the site for one without https.
bool NetworksFailure(int error) {
  return net::IsHostnameResolutionError(error) || error == net::ERR_NETWORK_CHANGED ||
         error == net::ERR_INTERNET_DISCONNECTED || error == net::ERR_ADDRESS_UNREACHABLE;
}

// A certificate that fails on this device's wrong clock: every https site would fail the
// same way, so the clock's notice shows, with its Set date and time, rather than the site
// being taken for one without https and loaded over http with no word of the clock
// (docs/cert-error-page.md). The engine already checked the clock when it asked Go about
// this error, so the classification here is the same one.
bool ClocksFault(const network::URLLoaderCompletionStatus& status, const GURL& url) {
  if (status.error_code != net::ERR_CERT_DATE_INVALID || !status.ssl_info) {
    return false;
  }
  std::string other_host;
  const std::string reason =
      CertificateErrorReason(status.error_code, *status.ssl_info, url, &other_host);
  return reason == "clock-behind" || reason == "clock-ahead";
}

}  // namespace

Try* Find(content::WebContents* contents, int64_t nav) {
  Tries* tries = contents ? Tries::FromWebContents(contents) : nullptr;
  if (!tries) {
    return nullptr;
  }
  auto it = tries->by_nav.find(nav);
  return it == tries->by_nav.end() ? nullptr : &it->second;
}

void Want(content::WebContents* contents, int64_t nav, const GURL& url) {
  Tries::CreateForWebContents(contents);
  Tries::FromWebContents(contents)->by_nav[nav].want = url;
}

void Forget(content::WebContents* contents, int64_t nav) {
  if (Tries* tries = contents ? Tries::FromWebContents(contents) : nullptr) {
    tries->by_nav.erase(nav);
  }
}

Interceptor::Interceptor(content::FrameTreeNodeId frame_tree_node_id, int64_t navigation_id)
    : frame_tree_node_id_(frame_tree_node_id), navigation_id_(navigation_id) {}

Interceptor::~Interceptor() = default;

Try* Interceptor::Current() {
  return Find(content::WebContents::FromFrameTreeNodeId(frame_tree_node_id_), navigation_id_);
}

void Interceptor::MaybeCreateLoader(
    const network::ResourceRequest& request,
    content::BrowserContext* browser_context,
    content::URLLoaderRequestInterceptor::LoaderCallback callback) {
  // A redirect restarts the request, and asks again.
  Try* t = Current();
  if (!t || !request.is_outermost_main_frame || request.method != "GET" ||
      !request.url.SchemeIs(url::kHttpScheme) || request.url != t->want) {
    std::move(callback).Run({});
    return;
  }
  t->want = GURL();
  if (Exempt(request.url)) {
    std::move(callback).Run({});
    return;
  }
  // The same http address again in one navigation: its https address sends back to it.
  if (t->seen.contains(request.url)) {
    t->upgraded = false;
    t->fell = true;
    t->why = "redirect-loop";
    std::move(callback).Run(RedirectTo(t->fallback));
    return;
  }
  // A host whose HSTS makes it https already is left to the network's own upgrade, so it
  // never falls back to http.
  content::WebContents* contents =
      content::WebContents::FromFrameTreeNodeId(frame_tree_node_id_);
  network::mojom::NetworkContext* network =
      contents->GetPrimaryMainFrame()->GetStoragePartition()->GetNetworkContext();
  network->IsHSTSActiveForHost(
      request.url.GetHost(), /*is_top_level_nav=*/true,
      mojo::WrapCallbackWithDefaultInvokeIfNotRun(
          base::BindOnce(&Interceptor::OnHsts, weak_factory_.GetWeakPtr(), request.url,
                         std::move(callback)),
          /*hsts=*/false));
}

void Interceptor::OnHsts(GURL url,
                         content::URLLoaderRequestInterceptor::LoaderCallback callback,
                         bool hsts) {
  Try* t = Current();
  if (!t || hsts) {
    std::move(callback).Run({});
    return;
  }
  t->seen.insert(url);
  t->upgraded = true;
  t->fallback = url;
  GURL::Replacements https;
  https.SetSchemeStr(url::kHttpsScheme);
  std::move(callback).Run(RedirectTo(url.ReplaceComponents(https)));
}

bool Interceptor::MaybeCreateLoaderForResponse(
    const network::URLLoaderCompletionStatus& status,
    const network::ResourceRequest& request,
    network::mojom::URLResponseHeadPtr* response_head,
    mojo::ScopedDataPipeConsumerHandle* response_body,
    mojo::PendingReceiver<network::mojom::URLLoaderClient>* client_receiver,
    blink::ThrottlingURLLoader* url_loader) {
  Try* t = Current();
  // Only a failed https try comes back: not a block of our own.
  if (status.error_code == net::OK || status.error_code == net::ERR_BLOCKED_BY_CLIENT ||
      !t || !t->upgraded || !request.is_outermost_main_frame) {
    return false;
  }
  t->upgraded = false;
  if (NetworksFailure(status.error_code) || ClocksFault(status, request.url)) {
    return false;
  }
  t->fell = true;
  t->why = net::IsCertificateError(status.error_code) ? "certificate"
           : status.error_code == net::ERR_TIMED_OUT  ? "timeout"
                                                      : "error";
  // client_ may have been bound for the upgrade's own redirect.
  client_.reset();
  *client_receiver = client_.BindNewPipeAndPassReceiver();
  auto head = network::mojom::URLResponseHead::New();
  net::RedirectInfo info = SetupRedirect(request, t->fallback, head.get());
  client_->OnReceiveRedirect(info, std::move(head));
  return true;
}

content::URLLoaderRequestInterceptor::RequestHandler Interceptor::RedirectTo(const GURL& to) {
  return base::BindOnce(&Interceptor::Redirect, weak_factory_.GetWeakPtr(), to);
}

void Interceptor::Redirect(const GURL& to,
                           const network::ResourceRequest& request,
                           mojo::PendingReceiver<network::mojom::URLLoader> receiver,
                           mojo::PendingRemote<network::mojom::URLLoaderClient> client) {
  receiver_.reset();
  client_.reset();
  receiver_.Bind(std::move(receiver));
  // Content cancelled the navigation.
  receiver_.set_disconnect_handler(base::BindOnce(
      [](Interceptor* self) {
        self->receiver_.reset();
        self->client_.reset();
      },
      base::Unretained(this)));
  client_.Bind(std::move(client));
  auto head = network::mojom::URLResponseHead::New();
  net::RedirectInfo info = SetupRedirect(request, to, head.get());
  client_->OnReceiveRedirect(info, std::move(head));
}

}  // namespace https_first
}  // namespace project_b
