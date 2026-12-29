#ifndef PROJECT_B_ENGINE_BROWSER_DOCUMENTS_H_
#define PROJECT_B_ENGINE_BROWSER_DOCUMENTS_H_

#include <cstddef>
#include <memory>
#include <string>

#include "content/public/browser/frame_tree_node_id.h"
#include "mojo/public/cpp/bindings/pending_remote.h"
#include "services/network/public/mojom/url_loader_factory.mojom.h"

namespace content {
class RenderFrameHost;
class BrowserContext;
class NavigationThrottleRegistry;
class WebContents;
}  // namespace content

namespace project_b {
namespace documents {

// A document's tab (docs/documents.md): its one page is a viewer the app gives as HTML, which
// draws a file nobody trusts. The page has a process and a storage of its own, in memory, which go
// with the tab; an opaque origin; no address it may connect to, which the browser and the
// network process hold; and no way to go anywhere. Its one way out is messages to the app. The
// engine knows a page and its messages, not what kind of file it shows.

// Makes such a tab's contents. Load shows the page in it.
std::unique_ptr<content::WebContents> Create(content::BrowserContext* context,
                                             std::string page);
bool Is(content::WebContents* contents);
// Whether a frame is such a tab's, known by its storage. Nothing of the browser's that a web
// page may ask for answers one: not printing, page scripts, files, permissions or full screen.
bool Is(content::RenderFrameHost* frame);
// Loads the page, or loads it afresh. The tab's address, to the app, is url: the file's.
void Load(content::WebContents* contents, const std::string& url);
std::string ShownURL(content::WebContents* contents);

// One message to the page, JSON or bytes. The page's own come as PB_EVENT_DOCUMENT_MESSAGE.
void Send(content::WebContents* contents, const char* data, size_t length, bool binary);
// A click, a tap or a key reached the page.
void Pressed(content::WebContents* contents);

// Stops every navigation in such a tab but the one each Load starts.
void AddThrottle(content::NavigationThrottleRegistry& registry);
// What answers a navigation to scheme in the tab, or null when it isn't a document's.
mojo::PendingRemote<network::mojom::URLLoaderFactory> LoaderFactory(
    const std::string& scheme,
    content::FrameTreeNodeId frame);

}  // namespace documents
}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_DOCUMENTS_H_
