#include "project_b/engine/browser/events.h"

#include <string>
#include <utility>

#include "base/time/time.h"
#include "build/build_config.h"
#include "components/input/native_web_keyboard_event.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_contents_user_data.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/https_first.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/common/block_rules.h"
#include "net/base/net_errors.h"
#include "third_party/blink/public/common/input/web_input_event.h"
#include "ui/base/page_transition_types.h"
#include "url/url_constants.h"

namespace project_b {
namespace events {

namespace {

// The scheme of the app's own links, as core/app's OpenAppLink takes them.
constexpr char kAppScheme[] = "project-b";

// A tab's navigation chain, as Chrome's RedirectHandler keeps one on Android: a press in the
// page starts one, as does a link another app sent (Engine::LoadURL from_app, Chrome's
// intent), and a server redirect or a navigation the page starts with no press, a script's as
// it loads, carries it on, for 15 seconds (its NAVIGATION_CHAIN_TIMEOUT_MILLIS). Anything else
// starts one that opens no app: the shell's, a reload, Back or Forward.
class Chain : public content::WebContentsUserData<Chain> {
 public:
  bool opens_apps = false;
  base::TimeTicks started;

 private:
  explicit Chain(content::WebContents* contents)
      : content::WebContentsUserData<Chain>(*contents) {}
  friend class content::WebContentsUserData<Chain>;
  WEB_CONTENTS_USER_DATA_KEY_DECL();
};

WEB_CONTENTS_USER_DATA_KEY_IMPL(Chain);

// Follow keeps the chain of handle, a navigation in a tab's main frame as it starts.
void Follow(content::NavigationHandle* handle) {
  Chain* chain = Chain::GetOrCreateForWebContents(handle->GetWebContents());
  if (handle->IsRendererInitiated() && !handle->HasUserGesture() &&
      !chain->started.is_null()) {
    return;
  }
  const ui::PageTransition how = handle->GetPageTransition();
  const bool from_app = !handle->IsRendererInitiated() && (how & ui::PAGE_TRANSITION_FROM_API);
  chain->opens_apps = (from_app || (handle->IsRendererInitiated() && handle->HasUserGesture())) &&
                      !(how & ui::PAGE_TRANSITION_FORWARD_BACK) &&
                      !ui::PageTransitionCoreTypeIs(how, ui::PAGE_TRANSITION_RELOAD);
  chain->started = base::TimeTicks::Now();
}

// The shell's id is 0, and a tab's is positive.
PBSurface SurfaceOf(content::WebContents* source) {
  return hooks::TabOf(source) == 0 ? PB_SURFACE_SHELL : PB_SURFACE_PAGE;
}

int64_t ModsOf(const input::NativeWebKeyboardEvent& event) {
  const int held = event.GetModifiers();
  int64_t mods = 0;
  if (held & blink::WebInputEvent::kControlKey) {
    mods |= PB_MOD_CTRL;
  }
  if (held & blink::WebInputEvent::kAltKey) {
    mods |= PB_MOD_ALT;
  }
  if (held & blink::WebInputEvent::kShiftKey) {
    mods |= PB_MOD_SHIFT;
  }
  if (held & blink::WebInputEvent::kMetaKey) {
    mods |= PB_MOD_CMD;
  }
  return mods;
}

}  // namespace

bool Key(content::WebContents* source,
         const input::NativeWebKeyboardEvent& event,
         PBKeyPhase phase) {
  // Key up and typed characters are no key press.
  if (event.GetType() != blink::WebInputEvent::Type::kRawKeyDown &&
      event.GetType() != blink::WebInputEvent::Type::kKeyDown) {
    return false;
  }
  hooks::Args args;
  args.Int(event.windows_key_code);
  args.Int(ModsOf(event));
  args.Int(phase);
  args.Int(SurfaceOf(source));
  PBValue result;
  return hooks::Ask(PB_EVENT_KEY, args, &result) && result.i != 0;
}

bool ChainOpensApps(content::WebContents* contents) {
#if BUILDFLAG(IS_ANDROID)
  Chain* chain = contents ? Chain::FromWebContents(contents) : nullptr;
  return chain && chain->opens_apps &&
         base::TimeTicks::Now() - chain->started <= base::Seconds(15);
#else
  return false;
#endif
}

void OutsideLink(content::WebContents* contents, const GURL& url) {
  const int64_t tab = contents ? hooks::TabOf(contents) : 0;
  if (tab <= 0) {
    return;
  }
  hooks::Args args;
  args.Int(tab);
  args.Str(url.spec());
  hooks::Fire(PB_EVENT_APP_LINK, args);
}

Gate::Gate(content::NavigationThrottleRegistry& registry)
    : content::NavigationThrottle(registry),
      contents_(registry.GetNavigationHandle().GetWebContents()
                    ? registry.GetNavigationHandle().GetWebContents()->GetWeakPtr()
                    : nullptr),
      nav_(registry.GetNavigationHandle().GetNavigationId()) {}

Gate::~Gate() {
  https_first::Forget(contents_.get(), nav_);
}

content::NavigationThrottle::ThrottleCheckResult Gate::WillStartRequest() {
  return Ask(/*redirect=*/false);
}

content::NavigationThrottle::ThrottleCheckResult Gate::WillRedirectRequest() {
  return Ask(/*redirect=*/true);
}

const char* Gate::GetNameForLogging() {
  return "project_b::events::Gate";
}

content::NavigationThrottle::ThrottleCheckResult Gate::Ask(bool redirect) {
  content::NavigationHandle* handle = navigation_handle();
  const int64_t tab = hooks::TabOf(handle->GetWebContents());
  if (tab > 0 && !redirect && handle->IsInPrimaryMainFrame()) {
    Follow(handle);
  }
  // The app's own links, which no page loads: Go hears only of one a press started in a
  // tab's own page, so a page can't open one by script, in a frame or by a redirect.
  if (handle->GetURL().SchemeIs(kAppScheme)) {
    if (tab > 0 && handle->IsInPrimaryMainFrame() && !redirect &&
        handle->HasUserGesture()) {
      hooks::Args args;
      args.Int(tab);
      args.Str(handle->GetURL().spec());
      hooks::Fire(PB_EVENT_APP_LINK, args);
    }
    return CANCEL_AND_IGNORE;
  }
  if (tab <= 0) {
    return PROCEED;
  }
  if (!handle->IsInPrimaryMainFrame()) {
    if (block_rules::Blocks(handle->GetURL())) {
      return BLOCK_REQUEST;
    }
    if (!handle->GetURL().SchemeIsHTTPOrHTTPS()) {
      return PROCEED;
    }
    // Go refuses a frame by the page it gives to show there, in the frame alone.
    hooks::Args frame;
    frame.Int(tab);
    frame.Str(handle->GetWebContents()->GetPrimaryMainFrame()->GetLastCommittedURL().spec());
    frame.Str(handle->GetURL().spec());
    PBValue refused;
    if (!hooks::Ask(PB_EVENT_FRAME_STARTING, frame, &refused)) {
      return PROCEED;
    }
    std::string page = hooks::TakeString(refused);
    if (page.empty()) {
      return PROCEED;
    }
    return {BLOCK_REQUEST, net::ERR_BLOCKED_BY_CLIENT, std::move(page)};
  }
  content::WebContents* contents = handle->GetWebContents();
  // A failed https try back at its http address: Go says whether it loads over http, or
  // stops for its notice to ask.
  https_first::Try* tried = https_first::Find(contents, nav_);
  if (redirect && tried && tried->fell && handle->GetURL() == tried->fallback) {
    tried->fell = false;
    handle->CancelNavigationTimeout();
    hooks::Args failed;
    failed.Int(tab);
    failed.Int(handle->GetNavigationId());
    failed.Str(tried->fallback.spec());
    failed.Str(tried->why);
    PBValue http;
    return hooks::Ask(PB_EVENT_HTTPS_FAILED, failed, &http) && http.i ? PROCEED
                                                                       : BLOCK_REQUEST;
  }
  hooks::Args args;
  args.Int(tab);
  args.Int(handle->GetNavigationId());
  args.Str(ShownURL(handle));
  PBValue result;
  if (!hooks::Ask(PB_EVENT_NAVIGATION_STARTING, args, &result)) {
    return PROCEED;
  }
  switch (result.i) {
    case PB_NAVIGATION_PROCEED:
      // The https try under way gets its time; then it fails, and falls back.
      if (tried && tried->upgraded && handle->GetURL().SchemeIs(url::kHttpsScheme)) {
        handle->SetNavigationTimeout(https_first::kFallbackDelay);
      }
      return PROCEED;
    case PB_NAVIGATION_UPGRADE:
      if (handle->GetURL().SchemeIs(url::kHttpScheme)) {
        https_first::Want(contents, nav_, handle->GetURL());
      }
      return PROCEED;
    case PB_NAVIGATION_ELSEWHERE:
      return CANCEL_AND_IGNORE;
  }
  return BLOCK_REQUEST;
}

}  // namespace events
}  // namespace project_b
