#include "project_b/engine/browser/page_tab.h"

#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <string>

#include "base/base64.h"
#include "base/json/json_writer.h"
#include "base/files/file_path.h"
#include "base/files/file_util.h"
#include "base/functional/bind.h"
#include "base/strings/string_util.h"
#include "base/strings/string_number_conversions.h"
#include "base/strings/stringprintf.h"
#include "base/strings/utf_string_conversions.h"
#include "base/task/thread_pool.h"
#include "base/values.h"
#include "build/build_config.h"
#include "components/input/native_web_keyboard_event.h"
#include "components/viz/common/frame_sinks/copy_output_result.h"
#include "components/spellcheck/spellcheck_buildflags.h"
#include "content/public/browser/browser_task_traits.h"
#include "content/public/browser/browser_thread.h"
#include "content/public/browser/context_menu_params.h"
#include "content/public/browser/keyboard_event_processing_result.h"
#include "content/public/browser/media_session.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/navigation_entry.h"
#include "content/public/common/url_constants.h"
#include "content/public/browser/navigation_handle.h"
#include "content/public/browser/navigation_handle_timing.h"
#include "content/public/browser/page.h"
#include "content/public/browser/picture_in_picture_window_controller.h"
#include "content/public/browser/devtools_agent_host.h"
#include "content/public/browser/render_frame_host.h"
#include "content/public/browser/render_widget_host.h"
#include "content/public/browser/render_widget_host_view.h"
#include "content/public/browser/ssl_status.h"
#include "content/public/browser/video_picture_in_picture_window_controller.h"
#include "content/public/browser/web_contents.h"
#include "content/public/browser/web_ui.h"
#include "net/cert/cert_status_flags.h"
#include "net/base/net_errors.h"
#include "net/base/ip_endpoint.h"
#include "net/dns/public/resolve_error_info.h"
#include "net/http/http_connection_info.h"
#include "net/ssl/ssl_info.h"
#include "project_b/engine/browser/certificates.h"
#include "project_b/engine/browser/desktop_site.h"
#include "project_b/engine/browser/documents.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/events.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/permissions.h"
#include "project_b/engine/browser/timeline.h"
#if BUILDFLAG(IS_ANDROID)
#include "project_b/engine/browser/video_window.h"
#endif
#include "project_b/engine/browser/window.h"
#include "project_b/engine/browser/dialogs.h"
#include "project_b/engine/browser/file_chooser.h"
#include "third_party/blink/public/common/input/web_gesture_event.h"
#include "third_party/blink/public/common/input/web_input_event.h"
#include "third_party/blink/public/common/manifest/manifest.h"
#include "third_party/blink/public/common/manifest/manifest_util.h"
#include "third_party/blink/public/mojom/context_menu/context_menu.mojom.h"
#include "third_party/blink/public/mojom/favicon/favicon_url.mojom.h"
#include "third_party/blink/public/mojom/manifest/manifest.mojom.h"
#include "third_party/skia/include/core/SkColor.h"
#include "ui/base/window_open_disposition.h"
#include "ui/events/keycodes/keyboard_codes.h"
#include "ui/gfx/codec/jpeg_codec.h"
#include "ui/gfx/codec/png_codec.h"
#include "ui/gfx/geometry/rect.h"
#include "ui/gfx/geometry/size_conversions.h"
#include "url/url_constants.h"

#if BUILDFLAG(IS_ANDROID)
#include "base/android/application_status_listener.h"
#include "components/embedder_support/android/delegate/html_color_picker_bridge.h"
#endif

#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
#include "project_b/engine/browser/spelling.h"
#endif

namespace project_b {

namespace {

// A page's picture for the tab switcher: a JPEG of about this quality, small enough to
// keep one for every tab, and the longest its copy may take once the compositor has the
// request before it is given up.
constexpr int kThumbnailQuality = 70;
constexpr base::TimeDelta kThumbnailTimeout = base::Seconds(2);
// How long after a page has drawn a new size its scrolling still counts as the size's own, and
// how long a page that hasn't drawn it yet is waited for.
constexpr base::TimeDelta kResizeSettles = base::Milliseconds(300);
constexpr base::TimeDelta kResizeTimeout = base::Seconds(3);

// What a press was on, in the words the context menu event has.
const char* MediumOf(blink::mojom::ContextMenuDataMediaType type) {
  switch (type) {
    case blink::mojom::ContextMenuDataMediaType::kImage:
      return "image";
    case blink::mojom::ContextMenuDataMediaType::kVideo:
      return "video";
    case blink::mojom::ContextMenuDataMediaType::kAudio:
      return "audio";
    case blink::mojom::ContextMenuDataMediaType::kCanvas:
      return "canvas";
    case blink::mojom::ContextMenuDataMediaType::kFile:
      return "file";
    case blink::mojom::ContextMenuDataMediaType::kPlugin:
      return "plugin";
    default:
      return "";
  }
}

// Why a navigation failed, in engine.Failure's words: the one place a net error becomes
// ours.
const char* FailureOf(net::Error error) {
  if (net::IsCertificateError(error)) {
    return "tls";
  }
  switch (error) {
    case net::ERR_NAME_NOT_RESOLVED:
    case net::ERR_NAME_RESOLUTION_FAILED:
      return "not-found";
    case net::ERR_INTERNET_DISCONNECTED:
      return "offline";
    case net::ERR_CONNECTION_REFUSED:
    case net::ERR_CONNECTION_RESET:
    case net::ERR_CONNECTION_CLOSED:
    case net::ERR_CONNECTION_ABORTED:
    case net::ERR_CONNECTION_FAILED:
      return "refused";
    case net::ERR_ADDRESS_UNREACHABLE:
    case net::ERR_ADDRESS_INVALID:
      return "unreachable";
    case net::ERR_TIMED_OUT:
    case net::ERR_CONNECTION_TIMED_OUT:
      return "timeout";
    case net::ERR_SSL_PROTOCOL_ERROR:
    case net::ERR_SSL_VERSION_OR_CIPHER_MISMATCH:
    case net::ERR_BAD_SSL_CLIENT_AUTH_CERT:
      return "tls";
    case net::ERR_PROXY_CONNECTION_FAILED:
    case net::ERR_TUNNEL_CONNECTION_FAILED:
    case net::ERR_MANDATORY_PROXY_CONFIGURATION_FAILED:
      return "proxy";
    case net::ERR_TOO_MANY_REDIRECTS:
      return "redirects";
    case net::ERR_EMPTY_RESPONSE:
    case net::ERR_INVALID_RESPONSE:
    case net::ERR_INVALID_HTTP_RESPONSE:
    case net::ERR_CONTENT_DECODING_FAILED:
    case net::ERR_RESPONSE_HEADERS_TOO_BIG:
      return "bad-response";
    case net::ERR_BLOCKED_BY_CLIENT:
    case net::ERR_BLOCKED_BY_ADMINISTRATOR:
    case net::ERR_BLOCKED_BY_RESPONSE:
    case net::ERR_BLOCKED_BY_CSP:
    case net::ERR_UNSAFE_PORT:
    case net::ERR_UNSAFE_REDIRECT:
      return "blocked";
    case net::ERR_FILE_NOT_FOUND:
    case net::ERR_ACCESS_DENIED:
      return "file";
    default:
      return "other";
  }
}

// DetailOf is what content knows of a failed navigation, as engine.LoadDetail's JSON, for
// the failed load's report (docs/crash-and-error-reports.md): the error, every address on
// the way, the protocol and the address it connected to, the name lookup's own error, the
// certificate's, and when each step came, in ms from the navigation's start. The proxy and
// the retries are the net log's to tell.
std::string DetailOf(content::NavigationHandle* handle, net::Error error) {
  base::DictValue d;
  d.Set("error", net::ErrorToShortString(error));
  d.Set("code", static_cast<int>(error));
  base::ListValue chain;
  for (const GURL& url : handle->GetRedirectChain()) {
    chain.Append(url.spec());
  }
  d.Set("chain", std::move(chain));
  if (handle->GetConnectionInfo() != net::HttpConnectionInfo::kUNKNOWN) {
    d.Set("connection", net::HttpConnectionInfoToString(handle->GetConnectionInfo()));
  }
  if (net::IPEndPoint socket = handle->GetSocketAddress(); socket.address().IsValid()) {
    d.Set("socket", socket.ToString());
  }
  const net::ResolveErrorInfo dns = handle->GetResolveErrorInfo();
  if (dns.error != net::OK) {
    d.Set("dnsError", net::ErrorToShortString(dns.error));
    d.Set("dnsSecure", dns.is_secure_network_error);
  }
  if (const std::optional<net::SSLInfo>& ssl = handle->GetSSLInfo();
      ssl && net::IsCertStatusError(ssl->cert_status)) {
    base::ListValue certificate;
    certificate.Append(net::ErrorToShortString(net::MapCertStatusToNetError(ssl->cert_status)));
    d.Set("certificate", std::move(certificate));
  }
  const base::TimeTicks start = handle->NavigationStart();
  const content::NavigationHandleTiming& t = handle->GetNavigationHandleTiming();
  base::ListValue steps;
  auto step = [&](const char* name, base::TimeTicks at) {
    if (at.is_null() || start.is_null()) {
      return;
    }
    base::DictValue s;
    s.Set("name", name);
    s.Set("ms", (at - start).InMillisecondsF());
    steps.Append(std::move(s));
  };
  step("request sent", t.first_request_start_time);
  step("name lookup started", t.first_request_domain_lookup_start_time);
  step("name lookup ended", t.first_request_domain_lookup_end_time);
  step("connect started", t.first_request_connect_start_time);
  step("TLS started", t.first_request_ssl_start_time);
  step("connected", t.first_request_connect_end_time);
  step("first response", t.first_response_start_time);
  step("last request sent", t.final_request_start_time);
  step("failed", t.request_failed_time);
  d.Set("steps", std::move(steps));
  return base::WriteJson(d).value_or(std::string());
}

}  // namespace

PageTab::PageTab(int64_t id,
                 std::unique_ptr<content::WebContents> contents,
                 const std::string& workspace,
                 bool internal)
    : WebContentsObserverHooks(contents.get()),
      id_(id),
      workspace_(workspace),
      internal_(internal),
      contents_(std::move(contents)) {
  hooks::TagTab(contents_.get(), id_);
  contents_->SetDelegate(this);
  if (!internal_) {
    desktop_site::Follow(contents_.get());
  }
  if (internal_) {
    contents_->SetPageBaseBackgroundColor(SK_ColorTRANSPARENT);
    // The first main frame was made inside WebContents::Create, before this observes, and
    // a page of ours may load into it.
    if (content::RenderWidgetHostView* view = contents_->GetRenderWidgetHostView()) {
      view->SetBackgroundColor(SK_ColorTRANSPARENT);
    }
  }
}

// One of our pages is transparent until it paints its own background, so the window's
// colour under it, our pages' background (window_android.cc SetColor, window_mac.mm
// PaintUnder), shows rather than white. The view belongs to the main frame, so it is set
// as each comes alive, as ShellPage does.
void PageTab::RenderFrameCreated(content::RenderFrameHost* frame) {
  if (internal_ && !frame->GetParent()) {
    if (content::RenderWidgetHostView* view = frame->GetView()) {
      view->SetBackgroundColor(SK_ColorTRANSPARENT);
    }
  }
  WebContentsObserverHooks::RenderFrameCreated(frame);
}

void PageTab::SendToPage(const std::string& json) {
  if (content::WebUI* web_ui = contents_->GetWebUI()) {
    std::vector<base::ValueView> args = {json};
    web_ui->CallJavascriptFunctionUnsafe("__shellReceive", args);
  }
}

PageTab::~PageTab() {
  // A dialog the page still shows goes with it. Content cancels a page's dialogs as it
  // is destroyed only through its delegate, which goes first, below: one left open kept
  // its page in Dialogs' list after the page was gone.
  Dialogs::Get()->CancelDialogs(contents_.get(), /*reset_state=*/true);
  // Tearing down the WebContents finishes its pending navigations, which would
  // otherwise arrive here mid-destruction.
  contents_->SetDelegate(nullptr);
  Observe(nullptr);
  contents_.reset();
}

// A page coming back from history already has its icon and may not announce it again,
// nor its title. One of our pages in a tab of ours is also on the timeline by its name,
// as the shell is.
void PageTab::DidFinishNavigation(content::NavigationHandle* handle) {
  if (handle->IsInPrimaryMainFrame() && handle->HasCommitted() &&
      !handle->IsSameDocument()) {
    timeline::Mark("tab.committed", "tab=" + base::NumberToString(id_));
    if (internal()) {
      timeline::PageCommitted(handle->GetURL().host(), handle);
    }
  }
  if (handle->IsInPrimaryMainFrame() && handle->HasCommitted() &&
      !handle->IsErrorPage() && !contents_->GetFaviconURLs().empty()) {
    FetchFavicon(contents_->GetFaviconURLs());
  }
  if (handle->IsInPrimaryMainFrame()) {
    ReportNavigation(handle);
  }
  WebContentsObserverHooks::DidFinishNavigation(handle);
  // After Go has the commit, so the tab it describes is the page now shown.
  if (handle->IsInPrimaryMainFrame() && handle->HasCommitted()) {
    ReportConnection();
  }
}

void PageTab::DidChangeVisibleSecurityState() {
  WebContentsObserverHooks::DidChangeVisibleSecurityState();
  ReportConnection();
}

// How the page shown reached it, in our terms (docs/daily-driver.md): content's security
// state stays here.
void PageTab::ReportConnection() {
  content::NavigationEntry* entry = contents_->GetController().GetVisibleEntry();
  int32_t state = PB_CONNECTION_NONE;
  std::string reason;
  scoped_refptr<net::X509Certificate> cert;
  if (entry) {
    const GURL& url = entry->GetURL();
    const content::SSLStatus& ssl = entry->GetSSL();
    if (url.SchemeIs(url::kHttpScheme)) {
      state = PB_CONNECTION_INSECURE;
      reason = "not-encrypted";
    } else if (url.SchemeIs(url::kHttpsScheme)) {
      state = PB_CONNECTION_SECURE;
      cert = ssl.certificate;
      if (net::IsCertStatusError(ssl.cert_status)) {
        state = PB_CONNECTION_INSECURE;
        reason = "certificate";
      } else if (ssl.content_status &
                 (content::SSLStatus::DISPLAYED_INSECURE_CONTENT |
                  content::SSLStatus::RAN_INSECURE_CONTENT |
                  content::SSLStatus::DISPLAYED_FORM_WITH_INSECURE_ACTION)) {
        state = PB_CONNECTION_INSECURE;
        reason = "mixed-content";
      }
    }
  }
  const bool same_cert =
      cert == connection_cert_ ||
      (cert && connection_cert_ && cert->EqualsIncludingChain(connection_cert_.get()));
  if (state == connection_ && reason == connection_reason_ && same_cert) {
    return;
  }
  connection_ = state;
  connection_reason_ = reason;
  connection_cert_ = cert;
  hooks::Args args;
  args.Int(id_);
  args.Int(state);
  args.Str(reason);
  args.Str(CertificateChainJSON(cert.get()));
  hooks::Fire(PB_EVENT_CONNECTION_CHANGED, args);
}

std::string ShownURL(content::NavigationHandle* handle) {
  if (documents::Is(handle->GetWebContents())) {
    return documents::ShownURL(handle->GetWebContents());
  }
  content::NavigationController& controller = handle->GetWebContents()->GetController();
  content::NavigationEntry* entry = handle->HasCommitted() ? controller.GetLastCommittedEntry()
                                                           : controller.GetPendingEntry();
  if (entry && entry->IsViewSourceMode()) {
    return std::string(content::kViewSourceScheme) + ":" + handle->GetURL().spec();
  }
  return handle->GetURL().spec();
}

// What a top-level navigation came to: where the tab's history stands, then the page it
// finished on, or why it failed. One a newer navigation replaced did neither.
void PageTab::ReportNavigation(content::NavigationHandle* handle) {
  {
    hooks::Args args;
    args.Int(id_);
    args.Bool(contents_->GetController().CanGoBack());
    args.Bool(contents_->GetController().CanGoForward());
    hooks::Fire(PB_EVENT_HISTORY_CHANGED, args);
  }
#if BUILDFLAG(IS_ANDROID)
  if (handle->HasCommitted() && !internal_) {
    hooks::Args args;
    args.Int(id_);
    args.Bool(desktop_site::Shown(contents_.get()));
    hooks::Fire(PB_EVENT_DESKTOP_SITE, args);
  }
#endif
  if (handle->HasCommitted() && !handle->IsErrorPage()) {
    hooks::Args args;
    args.Int(id_);
    args.Int(handle->GetNavigationId());
    args.Str(ShownURL(handle));
    hooks::Fire(PB_EVENT_NAVIGATION_FINISHED, args);
    if (!Title().empty()) {
      ReportTitle();
    }
    return;
  }
  const net::Error error = handle->GetNetErrorCode();
  // A document's page stays when it is refused another (documents.cc), whatever refused it.
  const bool stays = !handle->HasCommitted() && documents::Is(contents_.get());
  if (error == net::OK || error == net::ERR_ABORTED || stays) {
    // Nothing shows instead: the navigation became a download, was stopped, or had nothing
    // to show (a 204). The tab is still at the page it shows, so it ends as a failure with
    // no failure named, at that page's address: Go's address goes back to it, rather than
    // keeping one that would load, and download again, on a restore, and History counts no
    // visit.
    hooks::Args args;
    args.Int(id_);
    args.Int(handle->GetNavigationId());
    content::NavigationEntry* shown = contents_->GetController().GetLastCommittedEntry();
    args.Str(documents::Is(contents_.get()) ? ShownURL(handle)
             : !shown                        ? std::string()
             : shown->IsViewSourceMode() ? std::string(content::kViewSourceScheme) + ":" + shown->GetURL().spec()
                                         : contents_->GetLastCommittedURL().spec());
    args.Str(std::string());
    args.Str(std::string());
    hooks::Fire(PB_EVENT_NAVIGATION_FAILED, args);
    return;
  }
  {
    hooks::Args args;
    args.Int(id_);
    args.Int(handle->GetNavigationId());
    args.Str(ShownURL(handle));
    args.Str(FailureOf(error));
    args.Str(net::ErrorToShortString(error));
    args.Str(DetailOf(handle, error));
    hooks::Fire(PB_EVENT_NAVIGATION_FAILED, args);
  }
}

// The page's own title, empty when it has none: the shell falls back to the address.
std::string PageTab::Title() const {
  content::NavigationEntry* entry =
      contents_->GetController().GetLastCommittedEntry();
  return entry ? base::UTF16ToUTF8(entry->GetTitle()) : std::string();
}

void PageTab::ReportTitle() {
  // A document's tab goes by its file's name: its page could say anything.
  if (documents::Is(contents_.get())) {
    return;
  }
  hooks::Args args;
  args.Int(id_);
  args.Str(Title());
  hooks::Fire(PB_EVENT_TITLE_CHANGED, args);
}

void PageTab::Fire(PBEvent event) {
  hooks::Args args;
  args.Int(id_);
  hooks::Fire(event, args);
}

void PageTab::Fire(PBEvent event, bool value) {
  hooks::Args args;
  args.Int(id_);
  args.Bool(value);
  hooks::Fire(event, args);
}

void PageTab::DidFirstVisuallyNonEmptyPaint() {
  timeline::Mark("tab.first_paint", "tab=" + base::NumberToString(id_));
  WebContentsObserverHooks::DidFirstVisuallyNonEmptyPaint();
}

void PageTab::DidStartLoading() {
  Fire(PB_EVENT_LOADING_CHANGED, true);
  WebContentsObserverHooks::DidStartLoading();
}

void PageTab::DidStopLoading() {
  Fire(PB_EVENT_LOADING_CHANGED, false);
  WebContentsObserverHooks::DidStopLoading();
}

void PageTab::LoadProgressChanged(double progress) {
  hooks::Args args;
  args.Int(id_);
  args.Double(progress);
  hooks::Fire(PB_EVENT_LOAD_PROGRESS_CHANGED, args);
  WebContentsObserverHooks::LoadProgressChanged(progress);
}

void PageTab::DidChangeVerticalScrollDirection(
    viz::VerticalScrollDirection scroll_direction) {
  if (scroll_direction != viz::VerticalScrollDirection::kNull) {
    const bool down = scroll_direction == viz::VerticalScrollDirection::kDown;
    if (Resizing()) {
      held_down_ = down;
    } else {
      held_down_.reset();
      Fire(PB_EVENT_SCROLL_DIRECTION_CHANGED, down);
    }
  }
  WebContentsObserverHooks::DidChangeVerticalScrollDirection(scroll_direction);
}

void PageTab::PrimaryMainFrameWasResized(bool width_changed) {
  // Content calls this for more than a size: a colour scheme, a screen.
  content::RenderWidgetHostView* view = contents_->GetRenderWidgetHostView();
  const int height = view ? view->GetVisibleViewportSize().height() : 0;
  if (height && height != page_height_) {
    page_height_ = height;
    resized_at_ = base::TimeTicks::Now();
    drawing_size_.Reset();
    drawing_size_.Observe(view->GetRenderWidgetHost());
  }
  WebContentsObserverHooks::PrimaryMainFrameWasResized(width_changed);
}

void PageTab::RenderWidgetHostDidUpdateVisualProperties(content::RenderWidgetHost* host) {
  drawing_size_.Reset();
  resized_at_ = base::TimeTicks::Now();
}

void PageTab::RenderWidgetHostDestroyed(content::RenderWidgetHost* host) {
  drawing_size_.Reset();
}

bool PageTab::Resizing() const {
  return base::TimeTicks::Now() - resized_at_ < (drawing_size_.IsObserving() ? kResizeTimeout : kResizeSettles);
}

void PageTab::TitleWasSet(content::NavigationEntry* entry) {
  Engine::Get()->TabTitleChanged(this);
  ReportTitle();
  WebContentsObserverHooks::TitleWasSet(entry);
}

void PageTab::OnWebContentsFocused(
    content::RenderWidgetHost* render_widget_host) {
  Engine::Get()->TabFocused(this);
  Fire(PB_EVENT_TAB_FOCUSED);
  WebContentsObserverHooks::OnWebContentsFocused(render_widget_host);
}

// A page's renderer gone while its tab is hidden or the app is not in front is one Android
// ended for its memory, as it does to a background app's renderers, and is no crash: the
// page loads again where it was when it is next shown, with no notice. Only a renderer
// gone while its page is in front marks the tab Crashed. Chrome on Android tells the two
// apart so, by the tab and the activity alone (TabWebContentsObserver's
// primaryMainFrameRenderProcessGone), not by the exit's reason. The load is content's own
// LoadIfNecessary, from the page's history entry, so its scroll and form come back as a
// history load restores them: content runs it as the tab is shown again (the controller's
// SetActive), and when the app comes back in front with the page shown all along, which
// Chrome does in TabImpl.show. A desktop's renderer ends only by a crash or a kill, so
// there it is always marked.
void PageTab::PrimaryMainFrameRenderProcessGone(base::TerminationStatus status) {
#if BUILDFLAG(IS_ANDROID)
  content::NavigationController& controller = contents_->GetController();
  // Already waiting: the renderer it shares with another tab died again (Chrome's note).
  if (controller.NeedsReload()) {
    return WebContentsObserverHooks::PrimaryMainFrameRenderProcessGone(status);
  }
  bool shown = contents_->GetVisibility() == content::Visibility::VISIBLE;
  bool in_front = base::android::ApplicationStatusListener::GetState() ==
                  base::android::APPLICATION_STATE_HAS_RUNNING_ACTIVITIES;
  if (!shown || !in_front) {
    controller.SetNeedsReload();
    if (shown) {
      app_status_ = base::android::ApplicationStatusListener::New(base::BindRepeating(
          [](PageTab* tab, base::android::ApplicationState state) {
            if (state == base::android::APPLICATION_STATE_HAS_RUNNING_ACTIVITIES) {
              tab->contents_->GetController().LoadIfNecessary();
              tab->app_status_.reset();
            }
          },
          base::Unretained(this)));
    }
    return WebContentsObserverHooks::PrimaryMainFrameRenderProcessGone(status);
  }
#endif
  Fire(PB_EVENT_PAGE_CRASHED);
  WebContentsObserverHooks::PrimaryMainFrameRenderProcessGone(status);
}

void PageTab::DidUpdateFaviconURL(
    content::RenderFrameHost* render_frame_host,
    const std::vector<blink::mojom::FaviconURLPtr>& candidates,
    blink::mojom::FaviconUpdateReason reason) {
  FetchFavicon(candidates);
}

// The page's plain favicon, preferring one declared at a small size. Touch icons are
// for home screens and much bigger than a tab row wants.
void PageTab::FetchFavicon(
    const std::vector<blink::mojom::FaviconURLPtr>& candidates) {
  // A document's tab has no icon, as its name and address aren't its page's to choose either.
  if (documents::Is(contents_.get())) {
    return;
  }
  const blink::mojom::FaviconURL* best = nullptr;
  for (const auto& candidate : candidates) {
    if (candidate->icon_type != blink::mojom::FaviconIconType::kFavicon ||
        !candidate->icon_url.is_valid()) {
      continue;
    }
    bool small = false;
    for (const gfx::Size& size : candidate->icon_sizes) {
      small = small || size.width() <= 32;
    }
    if (!best || small) {
      best = candidate.get();
    }
  }
  const int request = ++favicon_request_;
  if (!best) {
    hooks::Args args;
    args.Int(id_);
    args.Str("");
    hooks::Fire(PB_EVENT_FAVICON_CHANGED, args);
    return;
  }
  contents_->DownloadImage(
      best->icon_url, /*is_favicon=*/true, gfx::Size(32, 32),
      /*max_bitmap_size=*/128, /*bypass_cache=*/false,
      base::BindOnce(&PageTab::OnFaviconDownloaded, weak_factory_.GetWeakPtr(),
                     request));
}

void PageTab::OnFaviconDownloaded(int request,
                                  int id,
                                  int http_status_code,
                                  const GURL& image_url,
                                  const std::vector<SkBitmap>& bitmaps,
                                  const std::vector<gfx::Size>& sizes) {
  if (request != favicon_request_) {
    return;
  }
  // The one nearest 32px, which the row shows at 16px on a 2x screen.
  const SkBitmap* best = nullptr;
  for (const SkBitmap& bitmap : bitmaps) {
    if (bitmap.empty()) {
      continue;
    }
    if (!best || std::abs(bitmap.width() - 32) < std::abs(best->width() - 32)) {
      best = &bitmap;
    }
  }
  std::optional<std::vector<uint8_t>> png;
  if (best) {
    png = gfx::PNGCodec::EncodeBGRASkBitmap(*best, /*discard_transparency=*/false);
  }
  hooks::Args args;
  args.Int(id_);
  args.Str(png ? "data:image/png;base64," + base::Base64Encode(*png) : "");
  hooks::Fire(PB_EVENT_FAVICON_CHANGED, args);
}

// The copy is the compositor's, of the page's surface as last drawn, scaled down there.
// Go asks just before the tab is hidden, and on Android it still completes once it is: the
// window's one compositor keeps the surface until the copy is done (DelegatedFrameHostAndroid
// takes a ScopedKeepSurfaceAlive for it). On a Mac a tab's view has a compositor of its own,
// which goes as it is hidden, so a copy not yet made may time out there.
void PageTab::CaptureThumbnail(int max_width) {
  content::RenderWidgetHostView* view = contents_->GetRenderWidgetHostView();
  if (!view || !view->IsSurfaceAvailableForCopy() || max_width <= 0) {
    return;
  }
  const gfx::Size pixels = gfx::ScaleToCeiledSize(view->GetViewBounds().size(),
                                                  view->GetDeviceScaleFactor());
  if (pixels.IsEmpty()) {
    return;
  }
  const int width = std::min(max_width, pixels.width());
  const gfx::Size size(
      width, std::max(1, pixels.height() * width / pixels.width()));
  view->CopyFromSurface(
      gfx::Rect(), size, kThumbnailTimeout,
      base::BindOnce(&PageTab::OnThumbnailCopied, weak_factory_.GetWeakPtr(),
                     ++thumbnail_request_, base::TimeTicks::Now()));
}

namespace {

// Writes the largest of bitmaps at path as a PNG, off the main thread, making its folder.
bool WriteImage(const base::FilePath& path, const std::vector<SkBitmap>& bitmaps) {
  const SkBitmap* best = nullptr;
  for (const SkBitmap& bitmap : bitmaps) {
    if (!bitmap.drawsNothing() && (!best || bitmap.width() > best->width())) {
      best = &bitmap;
    }
  }
  if (!best) {
    return false;
  }
  std::optional<std::vector<uint8_t>> png =
      gfx::PNGCodec::EncodeBGRASkBitmap(*best, /*discard_transparency=*/false);
  return png && base::CreateDirectory(path.DirName()) && base::WriteFile(path, *png);
}

void FireImageSaved(const std::string& path, bool ok) {
  hooks::Args args;
  args.Str(path);
  args.Int(ok ? 1 : 0);
  hooks::Fire(PB_EVENT_IMAGE_SAVED, args);
}

}  // namespace

// Not bound to the tab: an image fetched just before its tab closed is still written and
// told, as Go waits on every save it asked for.
void PageTab::SaveImage(const GURL& url, const std::string& path, int max_size) {
  contents_->DownloadImage(
      url, /*is_favicon=*/false, /*preferred_size=*/gfx::Size(),
      /*max_bitmap_size=*/std::max(0, max_size), /*bypass_cache=*/false,
      base::BindOnce(
          [](const std::string& path, int id, int http_status_code, const GURL& image_url,
             const std::vector<SkBitmap>& bitmaps, const std::vector<gfx::Size>& sizes) {
            if (bitmaps.empty()) {
              LOG(WARNING) << "save image: " << image_url.possibly_invalid_spec()
                           << " gave no image, status " << http_status_code;
              FireImageSaved(path, false);
              return;
            }
            base::ThreadPool::PostTaskAndReplyWithResult(
                FROM_HERE, {base::MayBlock(), base::TaskPriority::USER_VISIBLE},
                base::BindOnce(&WriteImage, base::FilePath::FromUTF8Unsafe(path), bitmaps),
                base::BindOnce(&FireImageSaved, path));
          },
          path));
}

namespace {

// An icon as PB_EVENT_MANIFEST has it, a line of its own.
std::string IconLine(const blink::Manifest::ImageResource& icon) {
  int largest = 0;
  for (const gfx::Size& size : icon.sizes) {
    largest = std::max(largest, std::min(size.width(), size.height()));
  }
  const bool plain =
      std::ranges::contains(icon.purpose, blink::mojom::ManifestImageResource_Purpose::ANY);
  return base::StringPrintf("%d %d %s\n", largest, plain ? 1 : 0, icon.src.spec().c_str());
}

}  // namespace

// Each page has its own list of the manifests it names, which content reads and keeps, also
// while the page is kept for going back.
void PageTab::PrimaryPageChanged(content::Page& page) {
  if (!internal()) {
    if (manifest_told_) {
      manifest_told_ = false;
      hooks::Args args;
      args.Int(id_);
      for (int i = 0; i < 5; ++i) {
        args.Str("");
      }
      args.Bool(false);
      for (int i = 0; i < 3; ++i) {
        args.Str("");
      }
      hooks::Fire(PB_EVENT_MANIFEST, args);
    }
    manifests_ = content::PageManifestManager::GetOrCreate(page)->GetAllSpecifiedManifests(
        base::BindRepeating(&PageTab::OnManifest, base::Unretained(this)));
  }
  WebContentsObserverHooks::PrimaryPageChanged(page);
}

void PageTab::OnManifest(const content::PageManifestManager::ManifestResult& manifest) {
  if (!manifest.has_value()) {
    return;
  }
  manifest_told_ = true;
  std::string icons;
  for (const blink::Manifest::ImageResource& icon : manifest->icons()) {
    icons += IconLine(icon);
  }
  hooks::Args args;
  args.Int(id_);
  args.Str(contents_->GetLastCommittedURL().spec());
  args.Str(manifest->id().spec());
  args.Str(base::UTF16ToUTF8(manifest->name().value_or(std::u16string())));
  args.Str(base::UTF16ToUTF8(manifest->short_name().value_or(std::u16string())));
  args.Str(manifest->start_url().spec());
  args.Bool(manifest->has_valid_specified_start_url());
  args.Str(manifest->scope().spec());
  args.Str(blink::DisplayModeToString(manifest->display()));
  const std::optional<SkColor> theme = manifest->theme_color();
  args.Str(theme ? base::StringPrintf("#%02x%02x%02x", SkColorGetR(*theme),
                                      SkColorGetG(*theme), SkColorGetB(*theme))
                 : std::string());
  args.Str(icons);
  hooks::Fire(PB_EVENT_MANIFEST, args);
}

// The JPEG is made off the main thread: a phone's screenful takes some milliseconds.
void PageTab::OnThumbnailCopied(int request,
                                base::TimeTicks asked,
                                const content::CopyFromSurfaceResult& result) {
  if (request != thumbnail_request_) {
    return;
  }
  if (!result.has_value() || result->bitmap.drawsNothing()) {
    LOG(WARNING) << "thumbnail: tab=" << id_ << " the copy failed";
    return;
  }
  const base::TimeTicks copied = base::TimeTicks::Now();
  const SkBitmap& bitmap = result->bitmap;
  base::ThreadPool::PostTaskAndReplyWithResult(
      FROM_HERE, {base::TaskPriority::USER_VISIBLE},
      base::BindOnce(
          [](const SkBitmap& bitmap) {
            return gfx::JPEGCodec::Encode(bitmap, kThumbnailQuality);
          },
          bitmap),
      base::BindOnce(&PageTab::OnThumbnailEncoded, weak_factory_.GetWeakPtr(),
                     request, copied - asked, copied,
                     gfx::Size(bitmap.width(), bitmap.height())));
}

void PageTab::OnThumbnailEncoded(int request,
                                 base::TimeDelta copy,
                                 base::TimeTicks copied,
                                 gfx::Size size,
                                 std::optional<std::vector<uint8_t>> jpeg) {
  if (request != thumbnail_request_) {
    return;
  }
  if (!jpeg) {
    LOG(WARNING) << "thumbnail: tab=" << id_ << " the JPEG failed";
    return;
  }
  const size_t bytes = jpeg->size();
  thumbnail_ = base::MakeRefCounted<base::RefCountedBytes>(std::move(*jpeg));
  ++thumbnail_revision_;
  timeline::Mark("tab.thumbnail",
                 base::StringPrintf("tab=%lld copy=%.1fms jpeg=%.1fms %dx%d %zuKB",
                                    static_cast<long long>(id_),
                                    copy.InMillisecondsF(),
                                    (base::TimeTicks::Now() - copied).InMillisecondsF(),
                                    size.width(), size.height(), bytes / 1024));
  hooks::Args args;
  args.Int(id_);
  args.Int(thumbnail_revision_);
  hooks::Fire(PB_EVENT_THUMBNAIL, args);
}

// A link in a tab of ours navigates the tab itself, whatever it asked for: Go's one check
// on every navigation keeps it to our pages there, and takes any other address to a new
// tab beside it.
content::WebContents* PageTab::OpenURLFromTab(
    content::WebContents* source,
    const content::OpenURLParams& params,
    base::OnceCallback<void(content::NavigationHandle&)> callback) {
  // Nowhere, from a document: a held key or a middle button on a link asks for a new tab with
  // no window opened, which the page's sandbox doesn't stop, and the address is the file's.
  if (documents::Is(contents_.get())) {
    return nullptr;
  }
  content::WebContents* target = source;
  if (params.disposition != WindowOpenDisposition::kCurrentTab && !internal()) {
    // A link asked for another tab, which is in this tab's workspace. Go hears about
    // the tab before its first navigation, so the gate finds it.
    PageTab* tab = Engine::Get()->CreateTab(workspace_);
    Engine::TabOpened(id_, tab->id(), params.url,
                      params.disposition != WindowOpenDisposition::kNewBackgroundTab,
                      /*new_window=*/false, params.user_gesture);
    target = tab->contents();
  }
  content::NavigationController::LoadURLParams load(params);
  // As Chrome's Navigate does (browser_navigator_params_utils.cc): the site's Desktop site.
  if (!internal()) {
    load.override_user_agent = desktop_site::OptionFor(target, params.url);
  }
  base::WeakPtr<content::NavigationHandle> handle =
      target->GetController().LoadURLWithParams(load);
  if (handle && callback) {
    std::move(callback).Run(*handle);
  }
  return target;
}

// A preload asks as a load the browser starts would (desktop_site.h).
content::NavigationController::UserAgentOverrideOption
PageTab::ShouldOverrideUserAgentForPreloading(const GURL& url) {
  if (internal_) {
    return WebContentsDelegateHooks::ShouldOverrideUserAgentForPreloading(url);
  }
  return desktop_site::OptionFor(contents_.get(), url);
}

// target=_blank and window.open arrive here with a WebContents content already made.
// Content loads it after this returns, in the tab it is given back.
//
// The new tab is in this tab's workspace. Content makes a tab that keeps its opener in the
// opener's SiteInstance, so in its workspace. One without, from target=_blank, rel=noopener
// or a page that COOP cuts off from its opener, it makes in a SiteInstance of its own in
// the profile's own storage. That one is dropped before it loads anything, and a tab made in
// this tab's workspace takes its place: content loads the WebContents returned here when
// its own is gone (kPwaNavigationCapturing, on by default), with the navigation it had for
// its own, referrer and form data included. Its sessionStorage starts empty in the
// workspace, as a tab's without an opener does anywhere, so no storage of the dropped one's
// is left with it.
//
// A tab of ours opens no window: its page's window.open goes nowhere, and the tab is asked
// to load the address itself, as its links are.
content::WebContents* PageTab::AddNewContents(
    content::WebContents* source,
    std::unique_ptr<content::WebContents> new_contents,
    const GURL& target_url,
    WindowOpenDisposition disposition,
    const blink::mojom::WindowFeatures& window_features,
    bool user_gesture,
    bool* was_blocked) {
  if (internal()) {
    new_contents.reset();
    contents_->GetController().LoadURLWithParams(
        content::NavigationController::LoadURLParams(target_url));
    return nullptr;
  }
  Engine* engine = Engine::Get();
  PageTab* tab = nullptr;
  if (engine->WorkspaceOf(new_contents->GetSiteInstance()) == workspace_) {
    tab = engine->AdoptTab(std::move(new_contents));
  } else {
    new_contents.reset();
    tab = engine->CreateTab(workspace_);
  }
  Engine::TabOpened(id_, tab->id(), target_url,
                    disposition != WindowOpenDisposition::kNewBackgroundTab,
                    /*new_window=*/false, user_gesture);
  return tab->contents();
}

// Go gets the key before the page does, and again when the page didn't use it; one Go
// doesn't use then goes to the menu bar.
content::KeyboardEventProcessingResult PageTab::PreHandleKeyboardEvent(
    content::WebContents* source,
    const input::NativeWebKeyboardEvent& event) {
  // Escape gives the mouse back whatever the page does with keys, and goes on to Go, as it
  // ends a page's full screen too.
  auto* view = source->GetRenderWidgetHostView();
  const bool freed =
      event.GetType() == blink::WebInputEvent::Type::kRawKeyDown &&
      event.windows_key_code == ui::VKEY_ESCAPE && view &&
      view->IsPointerLocked();
  if (freed) {
    pointer_freed_ = base::TimeTicks::Now();
    source->GotResponseToPointerLockRequest(
        blink::mojom::PointerLockResult::kUserRejected);
  }
  if (events::Key(source, event, PB_KEY_BEFORE_PAGE) || freed) {
    return content::KeyboardEventProcessingResult::HANDLED;
  }
  return WebContentsDelegateHooks::PreHandleKeyboardEvent(source, event);
}

bool PageTab::HandleKeyboardEvent(content::WebContents* source,
                                  const input::NativeWebKeyboardEvent& event) {
  return events::Key(source, event, PB_KEY_UNHANDLED) ||
         WebContentsDelegateHooks::HandleKeyboardEvent(source, event) ||
         Window::HandleUnhandledKey(event);
}

// A page's dialogs are Go's, drawn by the shell, on a phone too.
content::JavaScriptDialogManager* PageTab::GetJavaScriptDialogManager(
    content::WebContents* source) {
  return Dialogs::Get();
}

// A page's file input goes through Go first, then opens the system's picker: the Mac's
// panel, or the phone's own. Without it content says no and the input never opens.
void PageTab::RunFileChooser(content::RenderFrameHost* render_frame_host,
                             scoped_refptr<content::FileSelectListener> listener,
                             const blink::mojom::FileChooserParams& params) {
  if (documents::Is(render_frame_host)) {
    listener->FileSelectionCanceled();
    return;
  }
  FileChooser::Run(id_, render_frame_host, std::move(listener), params);
}

bool PageTab::CanEnterFullscreenModeForTab(content::RenderFrameHost* requesting_frame) {
  return !documents::Is(requesting_frame);
}

void PageTab::EnterFullscreenModeForTab(content::RenderFrameHost* requesting_frame,
                                        const blink::mojom::FullscreenOptions& options) {
  Fire(PB_EVENT_PAGE_FULL_SCREEN, true);
  WebContentsDelegateHooks::EnterFullscreenModeForTab(requesting_frame, options);
  SystemBarsHidden(true);
  SynchronizeVisualProperties();
}

void PageTab::ExitFullscreenModeForTab(content::WebContents* web_contents) {
  Fire(PB_EVENT_PAGE_FULL_SCREEN, false);
  WebContentsDelegateHooks::ExitFullscreenModeForTab(web_contents);
  SystemBarsHidden(false);
  SynchronizeVisualProperties();
}

// Chrome's rules: from a press, and not for a moment after the person's own Escape, so a page
// can't take the mouse straight back. One that let go of it itself may have it again.
void PageTab::RequestPointerLock(content::WebContents* web_contents,
                                 bool user_gesture,
                                 bool last_unlocked_by_target) {
  using blink::mojom::PointerLockResult;
  PointerLockResult result = PointerLockResult::kSuccess;
  if (!last_unlocked_by_target) {
    if (!user_gesture) {
      result = PointerLockResult::kRequiresUserGesture;
    } else if (base::TimeTicks::Now() - pointer_freed_ <
               base::Milliseconds(1250)) {
      result = PointerLockResult::kUserEscapeCooldown;
    }
  }
  web_contents->GotResponseToPointerLockRequest(result);
}

// Go knows whether the page has the screen: it decided how the window shows it.
bool PageTab::IsFullscreenForTabOrPending(
    const content::WebContents* web_contents) {
  hooks::Args args;
  args.Int(id_);
  PBValue result;
  if (hooks::Ask(PB_EVENT_IS_PAGE_FULL_SCREEN, args, &result)) {
    return result.i != 0;
  }
  return WebContentsDelegateHooks::IsFullscreenForTabOrPending(web_contents);
}

void PageTab::DidReceiveFindReply(int request_id,
                                  int number_of_matches,
                                  const gfx::Rect& selection_rect,
                                  int active_match_ordinal,
                                  bool final_update) {
  auto go = find_requests_.find(request_id);
  int go_request = go == find_requests_.end() ? request_id : go->second;
  if (final_update && go != find_requests_.end()) {
    find_requests_.erase(go);
  }
  hooks::Args args;
  args.Int(id_);
  args.Int(go_request);
  args.Int(number_of_matches);
  args.Int(active_match_ordinal);
  args.Bool(final_update);
  hooks::Fire(PB_EVENT_FIND_REPLY, args);
  WebContentsObserverHooks::DidReceiveFindReply(request_id, number_of_matches,
                                                selection_rect, active_match_ordinal,
                                                final_update);
}

// A right click, or a long press, in the page: Go says whether the shell draws the menu.
bool PageTab::HandleContextMenu(content::RenderFrameHost& render_frame_host,
                                const content::ContextMenuParams& params) {
  menu_referrer_ = content::Referrer(params.frame_url.GetAsReferrer(), params.referrer_policy);
  menu_frame_ = render_frame_host.GetGlobalId();
  menu_point_ = gfx::Point(params.x, params.y);
  hooks::Args args;
  args.Int(id_);
  args.Double(params.x);
  args.Double(params.y);
  // A document's links and pictures aren't the menu's to open or save: an address there can
  // carry the file's words out.
  const bool document = documents::Is(contents_.get());
  args.Str(document ? std::string() : params.link_url.spec());
  args.Str(document ? std::string() : base::UTF16ToUTF8(params.link_text));
  args.Str(document ? std::string() : params.src_url.spec());
  args.Str(MediumOf(params.media_type));
  args.Str(base::UTF16ToUTF8(params.selection_text));
  args.Bool(params.is_editable);
  // The frame as extensions know it (ExtensionApiFrameIdMap::GetFrameId).
  args.Str(params.frame_url.spec());
  args.Int(render_frame_host.IsInPrimaryMainFrame()
               ? 0
               : render_frame_host.GetFrameTreeNodeId().value());
  args.Bool(params.is_subframe);
  args.Str(base::UTF16ToUTF8(params.misspelled_word));
#if BUILDFLAG(USE_BROWSER_SPELLCHECKER)
  args.Str(base::JoinString(spelling::Suggestions(params.misspelled_word), "\n"));
#else
  args.Str("");
#endif
  PBValue result;
  if (hooks::Ask(PB_EVENT_CONTEXT_MENU, args, &result) && result.i != 0) {
    return true;
  }
  return WebContentsDelegateHooks::HandleContextMenu(render_frame_host, params);
}

// As Chrome's DevToolsWindow::InspectElement: the frame keeps the element until tools ask.
void PageTab::InspectMenuTarget() {
  if (content::RenderFrameHost* frame = content::RenderFrameHost::FromID(menu_frame_)) {
    content::DevToolsAgentHost::GetOrCreateForTab(contents())
        ->InspectElement(frame, menu_point_.x(), menu_point_.y());
  }
}

content::Referrer PageTab::MenuReferrer(const GURL& url) const {
  return content::Referrer::SanitizeForRequest(url, menu_referrer_);
}

bool PageTab::AskToClose() {
  if (!contents_->NeedToFireBeforeUnloadOrUnloadEvents()) {
    return false;
  }
  asking_to_close_ = true;
  // Content sends a page one question at a time: with the silent one still out, this one
  // follows its answer (BeforeUnloadFired).
  if (asking_unsaved_) {
    return true;
  }
  contents_->DispatchBeforeUnload(/*auto_cancel=*/false);
  return true;
}

// As Chrome asks a tab it may discard: with auto_cancel, content answers for the person that
// they stay, so a page that would ask says so and no dialog shows.
bool PageTab::AskUnsaved() {
  if (!contents_->NeedToFireBeforeUnload()) {
    return false;
  }
  // One question at a time, as content sends the page one: a second waits for the first's
  // answer, and the person's own close keeps its own.
  if (asking_unsaved_ || asking_to_close_) {
    return true;
  }
  asking_unsaved_ = true;
  contents_->DispatchBeforeUnload(/*auto_cancel=*/true);
  return true;
}

// A person's close ran the page's beforeunload (Engine::AskToCloseTab): its unload runs,
// and then CloseContents, only when they chose to leave. Content's default goes on either
// way, so Stay closed the tab too.
//
// AskUnsaved's answer comes here too. It never goes on to the unload: a page with nothing
// to lose would close there, while the person is still being asked about the others.
void PageTab::BeforeUnloadFired(content::WebContents* tab,
                                bool proceed,
                                bool* proceed_to_fire_unload) {
  if (asking_unsaved_) {
    asking_unsaved_ = false;
    *proceed_to_fire_unload = false;
    // A turn later: Go may close the tab as it hears, and content isn't done with it here.
    content::GetUIThreadTaskRunner({})->PostTask(
        FROM_HERE, base::BindOnce(&PageTab::UnsavedAnswered,
                                  weak_factory_.GetWeakPtr(), !proceed));
    return;
  }
  asking_to_close_ = false;
  *proceed_to_fire_unload = proceed;
}

void PageTab::UnsavedAnswered(bool unsaved) {
  if (asking_to_close_) {
    contents_->DispatchBeforeUnload(/*auto_cancel=*/false);
  }
  // Last: it may close the tab.
  hooks::Args args;
  args.Int(id_);
  args.Bool(unsaved);
  hooks::Fire(PB_EVENT_UNSAVED_ANSWERED, args);
}

// Content asks the tab's delegate to close or show it; Go decides.
void PageTab::CloseContents(content::WebContents* source) {
  Fire(PB_EVENT_CLOSE_REQUESTED);
  WebContentsDelegateHooks::CloseContents(source);
}

void PageTab::ActivateContents(content::WebContents* contents) {
  Fire(PB_EVENT_ACTIVATE_REQUESTED);
  WebContentsDelegateHooks::ActivateContents(contents);
}

// One video floats at a time, as in Chrome: another's takes its place.
content::PictureInPictureResult PageTab::EnterPictureInPicture(
    content::WebContents* web_contents) {
#if BUILDFLAG(IS_MAC)
  for (const auto& [id, other] : Engine::Get()->tabs()) {
    if (id != id_) {
      other->ReturnVideo();
    }
  }
  return content::PictureInPictureResult::kSuccess;
#else
#if BUILDFLAG(IS_ANDROID)
  // Only as the app is left: a page's own button is refused, as there is no window for it.
  if (MayFloat(id_)) {
    return content::PictureInPictureResult::kSuccess;
  }
#endif
  return WebContentsDelegateHooks::EnterPictureInPicture(web_contents);
#endif
}

void PageTab::ExitPictureInPicture() {
  ReturnVideo();
  WebContentsDelegateHooks::ExitPictureInPicture();
}

void PageTab::FloatVideo() {
  // A site's own handler for this answers first, else content asks the page's one video
  // (BrowserInitiatedAutomaticPictureInPicture). Go said the tab plays, unmuted; it is asked
  // again here, as the sound may have stopped since.
  content::MediaSession* session = content::MediaSession::GetIfExists(contents());
  if (session && contents()->IsCurrentlyAudible() && !contents()->IsAudioMuted() &&
      !contents()->HasPictureInPictureVideo()) {
    session->EnterAutoPictureInPicture();
  }
}

void PageTab::OnAudioStateChanged(bool audible) {
  WebContentsObserverHooks::OnAudioStateChanged(audible);
  ReportSound();
}

void PageTab::DidUpdateAudioMutingState(bool muted) {
  WebContentsObserverHooks::DidUpdateAudioMutingState(muted);
  ReportSound();
}

void PageTab::MediaPictureInPictureChanged(bool is_picture_in_picture) {
  WebContentsObserverHooks::MediaPictureInPictureChanged(is_picture_in_picture);
  ReportSound();
}

void PageTab::ReportSound() {
  hooks::Args args;
  args.Int(id_);
  args.Bool(contents_->IsCurrentlyAudible());
  args.Bool(contents_->IsAudioMuted());
  args.Bool(contents_->HasPictureInPictureVideo());
  hooks::Fire(PB_EVENT_TAB_SOUND, args);
}

void PageTab::ReturnVideo() {
  if (contents()->HasPictureInPictureVideo()) {
    content::PictureInPictureWindowController::GetOrCreateVideoPictureInPictureController(
        contents())
        ->Close(/*should_pause_video=*/false);
  }
}

// A phone's window always fills the screen, so a page's full screen there is its window
// without the system's bars.
void PageTab::SystemBarsHidden(bool hidden) {
  if (Engine::AppWindow* w = Engine::Get()->window(window_)) {
    w->window->SetSystemBarsHidden(hidden);
  }
}

// Content asks Go whether the page is in full screen as it sizes the page, and tells the
// page what it found.
void PageTab::SynchronizeVisualProperties() {
  if (content::RenderWidgetHostView* view = contents_->GetRenderWidgetHostView()) {
    view->GetRenderWidgetHost()->SynchronizeVisualProperties();
  }
}

bool PageTab::CheckMediaAccessPermission(
    content::RenderFrameHost* render_frame_host,
    const url::Origin& security_origin,
    blink::mojom::MediaStreamType type) {
  return Permissions::CheckMediaAccess(render_frame_host, security_origin, type);
}

void PageTab::RequestMediaAccessPermission(
    content::WebContents* web_contents,
    const content::MediaStreamRequest& request,
    content::MediaResponseCallback callback) {
  Permissions::RequestMediaAccess(web_contents, request, std::move(callback));
}

// Scrolling is no click, as in Chrome's DownloadRequestLimiter.
void PageTab::DidGetUserInteraction(const blink::WebInputEvent& event) {
  if (event.GetType() != blink::WebInputEvent::Type::kGestureScrollBegin) {
    clicked_ = true;
    documents::Pressed(contents_.get());
  } else if (held_down_) {
    // A finger moving up the screen, a negative hint, scrolls the page down.
    const float hint = static_cast<const blink::WebGestureEvent&>(event).data.scroll_begin.delta_y_hint;
    if (hint != 0 && (hint < 0) == *held_down_) {
      Fire(PB_EVENT_SCROLL_DIRECTION_CHANGED, *held_down_);
      held_down_.reset();
    }
  }
  last_input_ = blink::WebInputEvent::GetName(event.GetType());
  last_input_at_ = base::TimeTicks::Now();
  WebContentsObserverHooks::DidGetUserInteraction(event);
}

// A page's scale, in the timeline: a line as it leaves 1, as it comes back to 1, and at each
// half it has moved since the last line, so a pinch writes a few lines and not one a frame.
// A page of ours has been seen zoomed in by itself on a phone, rarely, and nobody has caught
// the moment (docs/fragility.md, "Settings zoomed by itself on a phone"); the line says what
// the tab was doing then: its view's size, whether it was loading, and the last input it took.
void PageTab::OnPageScaleFactorChanged(float page_scale_factor) {
  const bool crossed = (logged_scale_ == 1.f) != (page_scale_factor == 1.f);
  if (crossed || std::abs(page_scale_factor - logged_scale_) >= 0.5f) {
    gfx::Size view;
    if (content::RenderWidgetHostView* v =
            web_contents()->GetRenderWidgetHostView()) {
      view = v->GetViewBounds().size();
    }
    std::string input = "none";
    if (!last_input_at_.is_null()) {
      input = base::StringPrintf(
          "%s,%lldms", last_input_.c_str(),
          static_cast<long long>(
              (base::TimeTicks::Now() - last_input_at_).InMilliseconds()));
    }
    timeline::Mark(
        "tab.page_scale",
        base::StringPrintf("tab=%lld scale=%.2f was=%.2f view=%dx%d loading=%d "
                           "input=%s",
                           static_cast<long long>(id_), page_scale_factor,
                           logged_scale_, view.width(),
                           view.height(), web_contents()->IsLoading() ? 1 : 0,
                           input.c_str()));
    logged_scale_ = page_scale_factor;
  }
  WebContentsObserverHooks::OnPageScaleFactorChanged(page_scale_factor);
}

void PageTab::CanDownload(const GURL& url,
                          const std::string& request_method,
                          base::OnceCallback<void(bool)> callback) {
  // Our own pages download what the person asked of them, such as an exported spark.
  if (internal()) {
    std::move(callback).Run(true);
    return;
  }
  if (documents::Is(contents_.get())) {
    std::move(callback).Run(false);
    return;
  }
  const bool clicked = clicked_;
  clicked_ = false;
  Permissions::AskDownload(contents_.get(), clicked, std::move(callback));
}

bool PageTab::TakeFocus(content::WebContents* source, bool reverse) {
  Engine::Get()->FocusShellForTraversal(id_, reverse);
  return true;
}

#if BUILDFLAG(IS_ANDROID)
std::unique_ptr<content::ColorChooser> PageTab::OpenColorChooser(
    content::WebContents* web_contents,
    SkColor color,
    const std::vector<blink::mojom::ColorSuggestionPtr>& suggestions) {
  return std::make_unique<web_contents_delegate_android::HtmlColorPickerBridge>(
      web_contents, color, suggestions);
}
#endif

content::WebContents* PageTab::hook_contents() const {
  return contents_.get();
}

}  // namespace project_b
