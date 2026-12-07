// HTTPS first (docs/https-first.md): a tab's top-level http navigation that Go answered
// PB_NAVIGATION_UPGRADE is tried over https first, inside the same navigation, and one
// whose try fails comes back to its http address, where the gate asks Go
// (PB_EVENT_HTTPS_FAILED). Chromium's HttpsUpgradesInterceptor, carried over from //chrome
// without its Profile, prefs and metrics: Go keeps the policy and the hosts allowed.

#ifndef PROJECT_B_ENGINE_BROWSER_HTTPS_FIRST_H_
#define PROJECT_B_ENGINE_BROWSER_HTTPS_FIRST_H_

#include <cstdint>
#include <memory>
#include <optional>
#include <set>
#include <string>

#include "base/memory/weak_ptr.h"
#include "base/time/time.h"
#include "content/public/browser/frame_tree_node_id.h"
#include "content/public/browser/url_loader_request_interceptor.h"
#include "mojo/public/cpp/bindings/receiver.h"
#include "mojo/public/cpp/bindings/remote.h"
#include "mojo/public/cpp/system/data_pipe.h"
#include "net/base/request_priority.h"
#include "net/http/http_request_headers.h"
#include "services/network/public/cpp/resource_request.h"
#include "services/network/public/cpp/url_loader_completion_status.h"
#include "services/network/public/mojom/url_loader.mojom.h"
#include "url/gurl.h"

namespace content {
class WebContents;
}

namespace project_b {
namespace https_first {

// How long an upgraded navigation waits for its https address before it falls back: Chrome
// waits 3 seconds with no warning and 5 with one; one wait here, the longer, so a slow https
// site isn't taken for one without https.
inline constexpr base::TimeDelta kFallbackDelay = base::Seconds(5);

// One navigation's try over https, kept by its tab while the navigation runs.
struct Try {
  // want is the http address Go asked to upgrade, until the interceptor takes it.
  GURL want;
  // upgraded: the navigation is on its https try now; fallback is the http address it
  // came from.
  bool upgraded = false;
  GURL fallback;
  // fell: the try failed, and the navigation is on its way back to fallback, why.
  bool fell = false;
  std::string why;
  // seen is the http addresses this navigation has tried, to end a loop of redirects.
  std::set<GURL> seen;
};

// The try of contents's navigation nav, nullptr for none.
Try* Find(content::WebContents* contents, int64_t nav);
// Go asked for nav's url, an http address, to be tried over https.
void Want(content::WebContents* contents, int64_t nav, const GURL& url);
// nav has ended.
void Forget(content::WebContents* contents, int64_t nav);

// The interceptor of one navigation's requests, ContentBrowserClient's.
class Interceptor : public content::URLLoaderRequestInterceptor,
                    public network::mojom::URLLoader {
 public:
  Interceptor(content::FrameTreeNodeId frame_tree_node_id, int64_t navigation_id);
  Interceptor(const Interceptor&) = delete;
  Interceptor& operator=(const Interceptor&) = delete;
  ~Interceptor() override;

  // content::URLLoaderRequestInterceptor:
  void MaybeCreateLoader(
      const network::ResourceRequest& tentative_resource_request,
      content::BrowserContext* browser_context,
      content::URLLoaderRequestInterceptor::LoaderCallback callback) override;
  bool MaybeCreateLoaderForResponse(
      const network::URLLoaderCompletionStatus& status,
      const network::ResourceRequest& request,
      network::mojom::URLResponseHeadPtr* response_head,
      mojo::ScopedDataPipeConsumerHandle* response_body,
      mojo::PendingReceiver<network::mojom::URLLoaderClient>* client_receiver,
      blink::ThrottlingURLLoader* url_loader) override;

 private:
  // network::mojom::URLLoader: an artificial redirect follows nothing itself.
  void FollowRedirect(
      network::HttpRequestHeadersUpdateParams headers_update_params,
      const std::optional<GURL>& new_url) override {}
  void SetPriority(net::RequestPriority priority,
                   int intra_priority_value) override {}

  void OnHsts(GURL url,
              content::URLLoaderRequestInterceptor::LoaderCallback callback,
              bool hsts);
  RequestHandler RedirectTo(const GURL& to);
  void Redirect(const GURL& to,
                const network::ResourceRequest& request,
                mojo::PendingReceiver<network::mojom::URLLoader> receiver,
                mojo::PendingRemote<network::mojom::URLLoaderClient> client);
  Try* Current();

  const content::FrameTreeNodeId frame_tree_node_id_;
  const int64_t navigation_id_;
  mojo::Receiver<network::mojom::URLLoader> receiver_{this};
  mojo::Remote<network::mojom::URLLoaderClient> client_;
  base::WeakPtrFactory<Interceptor> weak_factory_{this};
};

}  // namespace https_first
}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_HTTPS_FIRST_H_
