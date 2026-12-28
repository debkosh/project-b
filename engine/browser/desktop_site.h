// Desktop site, on Android (docs/desktop-site.md): a page loaded as its site's desktop
// version, with Chrome on Android's desktop user agent, which content then lays out at a
// desktop width. Go says which sites; this keeps every web tab's loads to it, as Chrome's
// TabImpl and NavigationControllerAndroid do. Off Android, nothing.

#ifndef PROJECT_B_ENGINE_BROWSER_DESKTOP_SITE_H_
#define PROJECT_B_ENGINE_BROWSER_DESKTOP_SITE_H_

#include <string>
#include <vector>

#include "content/public/browser/navigation_controller.h"

class GURL;

namespace content {
class WebContents;
}

namespace project_b {
namespace desktop_site {

// Go's word: every site loads as its desktop site when by_default, but those of domains,
// and the other way round. A domain covers the hosts under it.
void SetSites(bool by_default, std::vector<std::string> domains);

// Gives a web tab's contents the desktop user agent to use when a load asks for it, as
// Chrome does for every tab (ContentUtils.setUserAgentOverride): a tab's first page, if a
// page opened it, follows the default.
void Follow(content::WebContents* contents);

// What a load the browser starts in contents says of the user agent, for url, or the page
// shown when url is empty: TRUE or FALSE where the site's choice differs from how the page
// shown was loaded, else INHERIT (TabImpl.calculateUserAgentOverrideOption).
content::NavigationController::UserAgentOverrideOption OptionFor(content::WebContents* contents,
                                                                 const GURL& url);

// Whether url is the Chrome Web Store's while extensions are on. It tells a phone to use a
// computer, so it always hears the desktop's user agent; its pages keep a phone's layout
// (ContentBrowserClient::OverrideWebPreferences).
bool IsStore(const GURL& url);

// Whether the page contents shows was loaded as its desktop site.
bool Shown(content::WebContents* contents);

// Loads the page shown again as its desktop site, or not, from the address that first led
// to it (NavigationControllerAndroid::SetUseDesktopUserAgentInternal). Nothing when it is
// already so, or on the tab's first blank page; says whether it loaded.
bool Switch(content::WebContents* contents, bool on);

// A reload's first step, as Chrome's (TabImpl.switchUserAgentIfNeeded): when the site's
// choice changed since the page loaded, switches it, which reloads it, and says so. For a
// web tab's contents, which Follow had.
bool SwitchIfNeeded(content::WebContents* contents);

}  // namespace desktop_site
}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_DESKTOP_SITE_H_
