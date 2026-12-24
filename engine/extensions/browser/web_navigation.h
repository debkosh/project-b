#ifndef PROJECT_B_ENGINE_EXTENSIONS_BROWSER_WEB_NAVIGATION_H_
#define PROJECT_B_ENGINE_EXTENSIONS_BROWSER_WEB_NAVIGATION_H_

#include <optional>

#include "base/memory/weak_ptr.h"
#include "base/values.h"
#include "content/public/browser/web_contents_observer.h"
#include "content/public/browser/web_contents_user_data.h"
#include "extensions/browser/extension_event_histogram_value.h"
#include "extensions/browser/extension_function.h"

namespace project_b {

// chrome.webNavigation: what each frame of a tab loads, step by step, told to the extensions
// with that permission. It follows Chrome's
// (chrome/browser/extensions/api/web_navigation/web_navigation_tab_observer.cc) for one tab,
// which has its id before anything loads in it here.
class WebNavigation : public content::WebContentsObserver,
                      public content::WebContentsUserData<WebNavigation> {
 public:
  WebNavigation(const WebNavigation&) = delete;
  WebNavigation& operator=(const WebNavigation&) = delete;
  ~WebNavigation() override;

 private:
  friend class content::WebContentsUserData<WebNavigation>;
  explicit WebNavigation(content::WebContents* web_contents);

  // content::WebContentsObserver:
  void RenderFrameDeleted(content::RenderFrameHost* frame) override;
  void RenderFrameHostChanged(content::RenderFrameHost* old_host,
                              content::RenderFrameHost* new_host) override;
  void DidStartNavigation(content::NavigationHandle* handle) override;
  void DidFinishNavigation(content::NavigationHandle* handle) override;
  void DOMContentLoaded(content::RenderFrameHost* frame) override;
  void DidFinishLoad(content::RenderFrameHost* frame,
                     const GURL& validated_url) override;
  void DidFailLoad(content::RenderFrameHost* frame,
                   const GURL& validated_url,
                   int error_code) override;
  void DidOpenRequestedURL(content::WebContents* new_contents,
                           content::RenderFrameHost* source,
                           const GURL& url,
                           const content::Referrer& referrer,
                           WindowOpenDisposition disposition,
                           ui::PageTransition transition,
                           bool started_from_context_menu,
                           bool renderer_initiated) override;

  // Sends what waits: that a page opened this tab, then the tab's first onBeforeNavigate,
  // which an extension expects in that order.
  void Flush();
  void FlushSoon();

  void SendError(content::RenderFrameHost* frame, const GURL& url, int code);

  // onCreatedNavigationTarget's details, when a page opened this tab, until they are sent.
  std::optional<base::DictValue> opened_;
  // The first onBeforeNavigate's.
  std::optional<base::DictValue> first_;

  base::WeakPtrFactory<WebNavigation> weak_factory_{this};

  WEB_CONTENTS_USER_DATA_KEY_DECL();
};

// webNavigation.getFrame and getAllFrames.
class WebNavigationGetFrameFunction : public ExtensionFunction {
 private:
  ~WebNavigationGetFrameFunction() override = default;
  ResponseAction Run() override;
};

class WebNavigationGetAllFramesFunction : public ExtensionFunction {
 private:
  ~WebNavigationGetAllFramesFunction() override = default;
  ResponseAction Run() override;
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_EXTENSIONS_BROWSER_WEB_NAVIGATION_H_
