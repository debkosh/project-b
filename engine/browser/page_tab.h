#ifndef PROJECT_B_ENGINE_BROWSER_PAGE_TAB_H_
#define PROJECT_B_ENGINE_BROWSER_PAGE_TAB_H_

#include <cstdint>
#include <map>
#include <memory>
#include <optional>
#include <string>
#include <vector>

#include "base/callback_list.h"
#include "base/memory/ref_counted_memory.h"
#include "base/memory/weak_ptr.h"
#include "base/scoped_observation.h"
#include "base/time/time.h"
#include "build/build_config.h"
#include "content/public/browser/global_routing_id.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/page_manifest_manager.h"
#include "content/public/browser/render_widget_host.h"
#include "content/public/browser/render_widget_host_observer.h"
#include "content/public/browser/render_widget_host_view.h"
#include "content/public/common/referrer.h"
#include "net/cert/x509_certificate.h"
#include "project_b/engine/browser/hooks_gen.h"
#include "third_party/skia/include/core/SkBitmap.h"
#include "ui/gfx/geometry/point.h"
#include "ui/gfx/geometry/size.h"

#if BUILDFLAG(IS_ANDROID)
namespace base::android {
class ApplicationStatusListener;
}
#endif

namespace project_b {

// One tab's connection to content. What is overridden here tells Go what its page does,
// as the events in pb_abi.h, or needs content's objects first. Each still calls its
// generated base after, which carries the raw hook to Go when something subscribed.
// The address a top-level navigation shows, as the person reads it: for a page's source,
// view-source: and the page's own, as Chromium keeps the page's own and marks its entry.
// Go records and shows the tab's address from it.
std::string ShownURL(content::NavigationHandle* handle);

class PageTab : public WebContentsObserverHooks,
                public WebContentsDelegateHooks,
                public content::RenderWidgetHostObserver {
 public:
  PageTab(int64_t id,
          std::unique_ptr<content::WebContents> contents,
          const std::string& workspace,
          bool internal);
  PageTab(const PageTab&) = delete;
  // Content numbers a find request itself; Go's number for it is what Go hears back.
  void MapFindRequest(int content_request, int go_request) {
    find_requests_[content_request] = go_request;
  }
  PageTab& operator=(const PageTab&) = delete;
  ~PageTab() override;

  int64_t id() const { return id_; }
  content::WebContents* contents() const { return contents_.get(); }
  // Go's id for the workspace the tab is in, "" for the profile's own storage. It never
  // changes.
  const std::string& workspace() const { return workspace_; }
  // Whether it is one of ours, a tab for our own pages, made for them (CreateInternalTab),
  // not a web tab. It never changes. On Android our pages and the web share one context, so
  // the context can't tell.
  bool internal() const { return internal_; }
  // Go's id for the window whose layout last showed this tab, 0 before any has.
  int64_t window() const { return window_; }
  void set_window(int64_t window) { window_ = window; }
  // A person closing it: false when its page has nothing to run first, else the page's own
  // question may come, and its close after (ask_to_close_tab in pb_abi.h).
  bool AskToClose();
  // Whether closing it would lose something, asked of its page (ask_unsaved in pb_abi.h).
  bool AskUnsaved();
  // Delivers one message from Go to our page in a tab of ours, as the shell gets its own.
  void SendToPage(const std::string& json);
  // Copies what the page shows now, at most max_width pixels across, and keeps it as a
  // JPEG in thumbnail(), telling Go with PB_EVENT_THUMBNAIL. A newer copy asked for while
  // one is on its way replaces it.
  void CaptureThumbnail(int max_width);
  // The latest picture of the page, or null before the first. It goes with the tab.
  scoped_refptr<base::RefCountedMemory> thumbnail() const { return thumbnail_; }
  // Fetches the image at url as the page would, from its cache when it has it, scaled down
  // to at most max_size pixels on its longer side (0 keeps its size), and writes it at path
  // as a PNG, telling Go with PB_EVENT_IMAGE_SAVED. The phone's long-press menu shares and
  // copies an image this way, and shows its thumbnail.
  void SaveImage(const GURL& url, const std::string& path, int max_size);
  // Floats the video its page plays with sound, and puts it back in the page, still playing
  // (docs/popout-video.md). Go says when.
  void FloatVideo();
  void ReturnVideo();
  // The referrer a download of url from the tab's last menu sends, as Chrome's Save Link As
  // does: the page the menu was opened on, under its referrer policy.
  content::Referrer MenuReferrer(const GURL& url) const;
  // Has the developer tools show what the tab's last menu was opened on, if its frame is still
  // there: those open now, or the next to open.
  void InspectMenuTarget();

 private:
  // content::WebContentsObserver:
  void DidFinishNavigation(content::NavigationHandle* handle) override;
  void RenderFrameCreated(content::RenderFrameHost* frame) override;
  void DidFirstVisuallyNonEmptyPaint() override;
  void DidStartLoading() override;
  void DidStopLoading() override;
  void LoadProgressChanged(double progress) override;
  void DidChangeVerticalScrollDirection(
      viz::VerticalScrollDirection scroll_direction) override;
  void DidChangeVisibleSecurityState() override;
  void DidGetUserInteraction(const blink::WebInputEvent& event) override;
  void OnPageScaleFactorChanged(float page_scale_factor) override;
  void TitleWasSet(content::NavigationEntry* entry) override;
  void OnWebContentsFocused(
      content::RenderWidgetHost* render_widget_host) override;
  void PrimaryMainFrameRenderProcessGone(
      base::TerminationStatus status) override;
  void PrimaryPageChanged(content::Page& page) override;
  void PrimaryMainFrameWasResized(bool width_changed) override;

  // content::RenderWidgetHostObserver, of the main frame's widget while it has a new size to
  // draw:
  void RenderWidgetHostDidUpdateVisualProperties(content::RenderWidgetHost* host) override;
  void RenderWidgetHostDestroyed(content::RenderWidgetHost* host) override;

  // Whether the page is moving to a new size, or just has.
  bool Resizing() const;
  void OnAudioStateChanged(bool audible) override;
  void DidUpdateAudioMutingState(bool muted) override;
  void MediaPictureInPictureChanged(bool is_picture_in_picture) override;
  void DidUpdateFaviconURL(
      content::RenderFrameHost* render_frame_host,
      const std::vector<blink::mojom::FaviconURLPtr>& candidates,
      blink::mojom::FaviconUpdateReason reason) override;

  // Tells Go what the tab plays, as PB_EVENT_TAB_SOUND.
  void ReportSound();
  // Hands Go the manifest the page shown names (docs/web-apps.md), as PB_EVENT_MANIFEST. One
  // that can't be read, Go isn't told of.
  void OnManifest(const content::PageManifestManager::ManifestResult& manifest);
  // Fetches the best of the page's icon candidates and hands it to Go as a PNG data
  // URL, or "" when there is none to show.
  void FetchFavicon(const std::vector<blink::mojom::FaviconURLPtr>& candidates);
  void OnFaviconDownloaded(int request,
                           int id,
                           int http_status_code,
                           const GURL& image_url,
                           const std::vector<SkBitmap>& bitmaps,
                           const std::vector<gfx::Size>& sizes);

  void OnThumbnailCopied(int request,
                         base::TimeTicks asked,
                         const content::CopyFromSurfaceResult& result);
  void OnThumbnailEncoded(int request,
                          base::TimeDelta copy,
                          base::TimeTicks copied,
                          gfx::Size size,
                          std::optional<std::vector<uint8_t>> jpeg);

  // content::WebContentsDelegate: these hand over content's objects, so they stay here.
  content::WebContents* hook_contents() const override;
  content::NavigationController::UserAgentOverrideOption ShouldOverrideUserAgentForPreloading(
      const GURL& url) override;
  content::WebContents* OpenURLFromTab(
      content::WebContents* source,
      const content::OpenURLParams& params,
      base::OnceCallback<void(content::NavigationHandle&)> callback) override;
  content::WebContents* AddNewContents(
      content::WebContents* source,
      std::unique_ptr<content::WebContents> new_contents,
      const GURL& target_url,
      WindowOpenDisposition disposition,
      const blink::mojom::WindowFeatures& window_features,
      bool user_gesture,
      bool* was_blocked) override;
  content::KeyboardEventProcessingResult PreHandleKeyboardEvent(
      content::WebContents* source,
      const input::NativeWebKeyboardEvent& event) override;
  bool HandleKeyboardEvent(content::WebContents* source,
                           const input::NativeWebKeyboardEvent& event) override;
  bool TakeFocus(content::WebContents* source, bool reverse) override;
  bool HandleContextMenu(content::RenderFrameHost& render_frame_host,
                         const content::ContextMenuParams& params) override;
  void CloseContents(content::WebContents* source) override;
  using WebContentsObserverHooks::BeforeUnloadFired;
  void BeforeUnloadFired(content::WebContents* tab,
                         bool proceed,
                         bool* proceed_to_fire_unload) override;
  void ActivateContents(content::WebContents* contents) override;
  content::PictureInPictureResult EnterPictureInPicture(
      content::WebContents* web_contents) override;
  void ExitPictureInPicture() override;
  bool IsFullscreenForTabOrPending(
      const content::WebContents* web_contents) override;
  void DidReceiveFindReply(int request_id,
                           int number_of_matches,
                           const gfx::Rect& selection_rect,
                           int active_match_ordinal,
                           bool final_update) override;

  // Tells Go one thing about this tab: the event with the tab's id, and a yes or no.
  void Fire(PBEvent event);
  void Fire(PBEvent event, bool value);
  void ReportNavigation(content::NavigationHandle* handle);
  void ReportTitle();
  std::string Title() const;
  void SynchronizeVisualProperties();
  void SystemBarsHidden(bool hidden);
  bool CanEnterFullscreenModeForTab(content::RenderFrameHost* requesting_frame) override;
  // Go hears of a page's full screen first, then the page is told its new size.
  void EnterFullscreenModeForTab(content::RenderFrameHost* requesting_frame,
                                 const blink::mojom::FullscreenOptions& options) override;
  void ExitFullscreenModeForTab(content::WebContents* web_contents) override;
  // A page hiding and holding the mouse, for games and 3D views: from a press, until Escape.
  void RequestPointerLock(content::WebContents* web_contents,
                          bool user_gesture,
                          bool last_unlocked_by_target) override;
  content::JavaScriptDialogManager* GetJavaScriptDialogManager(
      content::WebContents* source) override;
  void RunFileChooser(content::RenderFrameHost* render_frame_host,
                      scoped_refptr<content::FileSelectListener> listener,
                      const blink::mojom::FileChooserParams& params) override;
#if BUILDFLAG(IS_ANDROID)
  // Android has no colour picker inside the page, so a colour input asks for one.
  std::unique_ptr<content::ColorChooser> OpenColorChooser(
      content::WebContents* web_contents,
      SkColor color,
      const std::vector<blink::mojom::ColorSuggestionPtr>& suggestions)
      override;
#endif
  // A download the page is about to start, which the profile's Downloads asks about as
  // Chrome's asks its tab (docs/video-streams.md): Go decides, and may ask the person.
  void CanDownload(const GURL& url,
                   const std::string& request_method,
                   base::OnceCallback<void(bool)> callback) override;
  // getUserMedia, and whether a page may see its devices' names: Go decides.
  bool CheckMediaAccessPermission(content::RenderFrameHost* render_frame_host,
                                  const url::Origin& security_origin,
                                  blink::mojom::MediaStreamType type) override;
  void RequestMediaAccessPermission(content::WebContents* web_contents,
                                    const content::MediaStreamRequest& request,
                                    content::MediaResponseCallback callback) override;

  // Tells Go how the page shown reached it, when that changed.
  void ReportConnection();

  const int64_t id_;
  // What Go was last told of the connection: a PBConnection, and its reason.
  int32_t connection_ = 0;
  std::string connection_reason_;
  // The certificate chain last reported with it. Compared by its bytes, and worded as JSON
  // (certificates.h) only when it changed: content calls DidChangeVisibleSecurityState
  // often, and the driver's stats a million times.
  scoped_refptr<net::X509Certificate> connection_cert_;
  const std::string workspace_;
  const bool internal_;
  int64_t window_ = 0;
  std::unique_ptr<content::WebContents> contents_;
  // Counts favicon fetches, so a slow one for an earlier page is dropped.
  int favicon_request_ = 0;
  // The manifests the page shown names, and whether Go has one for it.
  base::CallbackListSubscription manifests_;
  bool manifest_told_ = false;
  // Counts the copies asked for, so only the newest is kept; revision counts those kept.
  int thumbnail_request_ = 0;
  int64_t thumbnail_revision_ = 0;
  scoped_refptr<base::RefCountedMemory> thumbnail_;
  // Content's find request numbers to Go's, until each one's final reply.
  std::map<int, int> find_requests_;
  // A click, a tap or a key reached the page since its last download: that download was
  // started by the person, as Chrome's limit on a page's downloads counts it.
  bool clicked_ = false;
  void UnsavedAnswered(bool unsaved);
  // AskUnsaved waits for the page: the next BeforeUnloadFired is its answer.
  bool asking_unsaved_ = false;
  // AskToClose waits for the page, or for the person at its question.
  bool asking_to_close_ = false;
  // For the page scale's line in the timeline (OnPageScaleFactorChanged): the scale the
  // last line gave, and the last touch, click or key the page took, with its time.
  float logged_scale_ = 1.f;
  std::string last_input_;
  base::TimeTicks last_input_at_;
  // A new size moves the page by itself: at its end, a taller page goes back up, and a shorter
  // one down. Those directions aren't the person's, and a shell that hid or showed its bars by
  // them would resize the page again, without end. page_height_ is the height the page was last
  // given, and resized_at_ when it was, then when it had drawn it. A direction meanwhile is
  // kept in held_down_, and Go hears of it when the person starts to scroll that way: content
  // says each direction once, so it wouldn't come again.
  int page_height_ = 0;
  base::TimeTicks resized_at_;
  // When Escape last took the mouse back from the page.
  base::TimeTicks pointer_freed_;
  std::optional<bool> held_down_;
  base::ScopedObservation<content::RenderWidgetHost, content::RenderWidgetHostObserver> drawing_size_{this};
  // The frame the last menu was opened on, and its referrer policy.
  content::Referrer menu_referrer_;
  // That frame, and where in the page the menu was opened.
  content::GlobalRenderFrameHostId menu_frame_;
  gfx::Point menu_point_;
#if BUILDFLAG(IS_ANDROID)
  // While a page Android ended with the app paused, its page still shown, waits for its
  // reload: the app back in front reloads it (PrimaryMainFrameRenderProcessGone).
  std::unique_ptr<base::android::ApplicationStatusListener> app_status_;
#endif
  base::WeakPtrFactory<PageTab> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_PAGE_TAB_H_
