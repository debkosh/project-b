// What the adapter tells Go about a tab's page and about keys: the events 60 to 79 in
// pb_abi.h. They say what happened in the engine interface's own terms, so nothing in
// Go reads content's hooks to know it. A tab's own are fired by PageTab; the two that
// more than a tab needs are here.

#ifndef PROJECT_B_ENGINE_BROWSER_EVENTS_H_
#define PROJECT_B_ENGINE_BROWSER_EVENTS_H_

#include <cstdint>

#include "base/memory/weak_ptr.h"
#include "content/public/browser/navigation_throttle.h"
#include "project_b/engine/abi/pb_abi.h"

class GURL;

namespace content {
class WebContents;
}

namespace input {
struct NativeWebKeyboardEvent;
}

namespace project_b {
namespace events {

// Asks Go about a key press in one of our pages or a tab's, source, and returns whether
// Go used it. Anything but a key press is no question, and nobody's.
bool Key(content::WebContents* source,
         const input::NativeWebKeyboardEvent& event,
         PBKeyPhase phase);

// The gate: every top-level navigation in a tab, ours too, asks Go before it starts and
// on each redirect. One Go takes to another tab is dropped with nothing shown, the tab
// staying as it was. A frame inside a tab's page is refused on a blocked host
// (block_rules.h). The shell's and the picker's navigations go on unasked. A navigation to
// one of the app's own links, project-b:, is dropped wherever it is, and Go hears of it
// only when a press started it in a tab's own page (PB_EVENT_APP_LINK).
// Tells Go of a press in a tab's own page on a link to another app, url, whose scheme
// nothing here loads, as PB_EVENT_APP_LINK, which also carries the app's own: Go hands it to
// the OS (core/app's openOutside). A press's alone: HandleExternalProtocol asks for one in
// the main frame with a user gesture, which a redirect it started keeps, as Chrome lets a
// tapped short link reach an app, or one in a chain that opens apps (ChainOpensApps). Nothing
// for the shell's pages or a tab that's gone.
void OutsideLink(content::WebContents* contents, const GURL& url);

// Whether contents's navigation now is in a chain that opens apps, on Android: one a press in
// its page started, or a link another app sent, then server redirects and navigations its
// pages start with no press, a script's as it loads, for 15 seconds, as Chrome's
// RedirectHandler counts one. A link to another app there is the press's or the sending
// app's: a page a tap or another app opened can hand on to an app as it loads, as wa.me's
// chat links do ("Open app"). Not after a reload, Back or Forward, nor the shell's own; and
// never on a desktop, where Chrome asks first.
bool ChainOpensApps(content::WebContents* contents);

// An http navigation Go answers PB_NAVIGATION_UPGRADE is tried over https first
// (https_first.h); the gate gives the try its time, and when it comes back to its http
// address asks Go, PB_EVENT_HTTPS_FAILED, whether it loads over http.
class Gate : public content::NavigationThrottle {
 public:
  explicit Gate(content::NavigationThrottleRegistry& registry);
  ~Gate() override;

  // content::NavigationThrottle:
  ThrottleCheckResult WillStartRequest() override;
  ThrottleCheckResult WillRedirectRequest() override;
  const char* GetNameForLogging() override;

 private:
  ThrottleCheckResult Ask(bool redirect);
  // The tab's https try, kept until the navigation ends.
  base::WeakPtr<content::WebContents> contents_;
  const int64_t nav_;
};

}  // namespace events
}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_EVENTS_H_
