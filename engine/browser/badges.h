#ifndef PROJECT_B_ENGINE_BROWSER_BADGES_H_
#define PROJECT_B_ENGINE_BROWSER_BADGES_H_

#include "mojo/public/cpp/bindings/pending_receiver.h"
#include "third_party/blink/public/mojom/badging/badging.mojom-forward.h"

namespace content {
class RenderFrameHost;
struct ServiceWorkerVersionBaseInfo;
}  // namespace content

namespace project_b::badges {

// navigator.setAppBadge and clearAppBadge, from a page and from a service worker, as in a push:
// each call goes to Go as PB_EVENT_BADGE (docs/web-apps.md).
void BindForFrame(content::RenderFrameHost* frame,
                  mojo::PendingReceiver<blink::mojom::BadgeService> receiver);
void BindForServiceWorker(const content::ServiceWorkerVersionBaseInfo& worker,
                          mojo::PendingReceiver<blink::mojom::BadgeService> receiver);

}  // namespace project_b::badges

#endif  // PROJECT_B_ENGINE_BROWSER_BADGES_H_
