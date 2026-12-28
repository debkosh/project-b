#ifndef PROJECT_B_ENGINE_BROWSER_SCREEN_SHARE_H_
#define PROJECT_B_ENGINE_BROWSER_SCREEN_SHARE_H_

#include "content/public/browser/media_stream_request.h"

namespace project_b {
namespace screen_share {

// Whether this system has a picker of its own that content can open: macOS 26.4 and later.
bool Available();

// getDisplayMedia: macOS's own picker opens, and the page gets the window or the screen the
// person picks there, with no sound. Cancelled, the page is refused. macOS shows that it is
// shared, with a way to stop, in its menu bar.
void Pick(const content::MediaStreamRequest& request,
          content::MediaResponseCallback callback);

}  // namespace screen_share
}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_SCREEN_SHARE_H_
