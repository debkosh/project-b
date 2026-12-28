// The window on Android: one SurfaceView and one compositor drawing the shell's layer over the
// shown page's. Android can't blend two SurfaceViews, so unlike the Mac there's one surface here
// and not a view per page. Touches still go by views: see BrowserWindow.java.

#include <string>
#include <vector>

#include "base/android/jni_android.h"
#include "base/android/jni_array.h"
#include "base/android/jni_string.h"
#include "base/android/scoped_java_ref.h"
#include "base/check.h"
#include "base/functional/bind.h"
#include "base/location.h"
#include "base/task/sequenced_task_runner.h"
#include "base/memory/raw_ptr.h"
#include "cc/slim/layer.h"
#include "cc/slim/solid_color_layer.h"
#include "content/public/browser/android/compositor.h"
#include "content/public/browser/android/compositor_client.h"
#include "content/public/browser/browser_child_process_observer.h"
#include "content/public/browser/child_process_data.h"
#include "content/public/browser/navigation_controller.h"
#include "content/public/browser/web_contents.h"
#include "content/public/common/process_type.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/browser_main_parts.h"
#include "project_b/engine/browser/engine.h"
#include "project_b/engine/browser/go.h"
#include "project_b/engine/browser/hooks.h"
#include "project_b/engine/browser/page_tab.h"
#include "project_b/engine/browser/timeline.h"
#include "project_b/engine/browser/window.h"
#include "third_party/skia/include/core/SkColor.h"
#include "ui/android/view_android.h"
#include "ui/android/window_android.h"
#include "ui/gfx/geometry/point_f.h"
#include "ui/gfx/geometry/size.h"

#if BUILDFLAG(PB_EXTENSIONS)
#include "project_b/engine/extensions/browser/extensions.h"
#endif

// Must come after all headers that specialize FromJniType() / ToJniType().
#include "project_b/engine/android/jni_headers/BrowserWindow_jni.h"

using base::android::AttachCurrentThread;
using base::android::JavaRef;
using base::android::ScopedJavaGlobalRef;

namespace project_b {

// The native side of BrowserWindow.java.
class BrowserWindow : public content::CompositorClient,
                      public content::BrowserChildProcessObserver {
 public:
  BrowserWindow(JNIEnv* env,
                const JavaRef<jobject>& obj,
                ui::WindowAndroid* window_android)
      : java_(env, obj), root_(cc::slim::SolidColorLayer::Create()) {
    root_->SetBackgroundColor(SkColors::kWhite);
    root_->SetIsDrawable(true);
    compositor_.reset(content::Compositor::Create(this, window_android));
    compositor_->SetRootLayer(root_);
    content::BrowserChildProcessObserver::Add(this);
  }

  const JavaRef<jobject>& java() const { return java_; }

  // Whether an activity's views are the window's. None while the app runs on with no
  // screen, for a download, after its activity went (BrowserActivity.onDestroy).
  bool attached() const { return !java_.is_null(); }

  // The activity went: its compositor goes with its surface, and Java hears nothing more.
  // The layers, the shell and the pages stay, for the next activity.
  void Detach(JNIEnv* env) {
    ClosePopup();
    compositor_.reset();
    java_.Reset();
    surface_format_ = 0;
  }

  // A new activity's views, and a compositor for its window, drawing the same layers.
  void Attach(JNIEnv* env,
              const JavaRef<jobject>& obj,
              ui::WindowAndroid* window_android) {
    java_.Reset(env, obj);
    compositor_.reset(content::Compositor::Create(this, window_android));
    compositor_->SetRootLayer(root_);
    surface_format_ = 0;
  }

  // Children draw in order: the shown page first, the shell last, on top.
  void SetShell(content::WebContents* contents) {
    root_->AddChild(contents->GetNativeView()->GetLayer());
  }

  // A shell page's layer leaves when the window shows another shell.
  void RemoveShell(content::WebContents* contents) {
    contents->GetNativeView()->GetLayer()->RemoveFromParent();
  }

  // An extension's popup, over the shell too.
  void SetPopup(content::WebContents* contents) {
    root_->AddChild(contents->GetNativeView()->GetLayer());
  }

  // Only the shown page's layer is in the tree.
  void ShowPage(content::WebContents* contents) {
    if (shown_) {
      shown_->GetNativeView()->GetLayer()->RemoveFromParent();
    }
    shown_ = contents;
    root_->InsertChild(contents->GetNativeView()->GetLayer(), 0);
  }

  void RemovePage(content::WebContents* contents) {
    if (shown_ == contents) {
      contents->GetNativeView()->GetLayer()->RemoveFromParent();
      shown_ = nullptr;
    }
  }

  // Where nothing else draws: before the shell's first frame, under a crashed page, and
  // under one of our pages that has yet to draw, which is transparent until it does
  // (PageTab::RenderFrameCreated). Our pages' own background, so opening one never
  // flashes white or the frame colour.
  void SetColor(uint32_t rgb) {
    root_->SetBackgroundColor(SkColor4f::FromColor(SkColorSetRGB(
        (rgb >> 16) & 0xff, (rgb >> 8) & 0xff, rgb & 0xff)));
  }

  void ListenForState(base::RepeatingCallback<void(const Window::State&)> cb) {
    on_state_ = std::move(cb);
    ReportState();
  }

  // Called from Java.
  void SurfaceCreated(JNIEnv* env) { surface_format_ = 0; }

  void SurfaceDestroyed(JNIEnv* env) {
    compositor_->PreserveChildSurfaceControls();
    compositor_->SetSurface(nullptr, false, nullptr);
    surface_format_ = 0;
  }

  void SurfaceChanged(JNIEnv* env,
                      int32_t format,
                      int32_t width,
                      int32_t height,
                      const JavaRef<jobject>& surface) {
    if (surface_format_ != format) {
      surface_format_ = format;
      compositor_->SetSurface(surface, /*can_be_used_with_surface_control=*/true,
                              nullptr);
    }
    gfx::Size size(width, height);
    compositor_->SetWindowBounds(size);
    root_->SetBounds(size);
  }

  // Our pages' background for the theme Java shows, where nothing draws.
  void PageColorShown(JNIEnv* env, int32_t rgb) { SetColor(rgb); }

  void FontScaleChanged(JNIEnv* env, float scale) { Engine::SetFontScale(scale); }

  void SizeChanged(JNIEnv* env, double width, double height) {
    size_ = gfx::SizeF(width, height);
    ReportState();
  }

  void ContentsMoved(JNIEnv* env,
                     const JavaRef<jobject>& jcontents,
                     int32_t left,
                     int32_t top,
                     int32_t width,
                     int32_t height) {
    content::WebContents* contents =
        content::WebContents::FromJavaWebContents(jcontents);
    ui::ViewAndroid* view = contents->GetNativeView();
    view->GetLayer()->SetPosition(gfx::PointF(left, top));
    view->OnPhysicalBackingSizeChanged(gfx::Size(width, height));
  }

  // The phone's back key goes to the shell while it has something open the key closes;
  // then goes back in the tab's history; and on a tab with none, as a tab of ours, closes
  // it, the tab used before it taking its place. Closing the last tab closes the window,
  // and so the app. Android has one window, 1.
  // Whether the shell has something open the back key closes, which Escape closes too.
  bool ShellOpen(JNIEnv* env) {
    Engine::AppWindow* window = Engine::Get()->window(1);
    return window && window->shell_back;
  }

  bool BackKey(JNIEnv* env) {
    if (ClosePopup()) {
      return true;
    }
    if (Engine::Get()->window(1)->shell_back) {
      hooks::Args args;
      args.Int(1);
      args.Str(R"({"t":"backKey"})");
      hooks::Fire(PB_EVENT_SHELL_MESSAGE, args);
      return true;
    }
    Engine::AppWindow* window = Engine::Get()->window(1);
    if (window->visible.empty()) {
      return false;
    }
    PageTab* tab = Engine::Get()->FocusedTab(window);
    hooks::Args args;
    args.Int(1);
    args.Str(tab && tab->contents()->GetController().CanGoBack()
                 ? R"({"t":"back"})"
                 : R"({"t":"closeTab","then":"recent"})");
    hooks::Fire(PB_EVENT_SHELL_MESSAGE, args);
    return true;
  }

  // A press outside an extension's popup.
  void PopupDismissed(JNIEnv* env) { ClosePopup(); }

  void Stop(JNIEnv* env) { Go().stop(); }

  // A message from the native shell, as chrome.send('shell') brings one from a shell's
  // page. It crosses in a task of its own, so one the shell sends while Go is calling it
  // (shown, in answer to the snapshot) never re-enters Go. Android has one window, 1.
  void ShellMessage(JNIEnv* env, const JavaRef<jstring>& jjson) {
    std::string json = base::android::ConvertJavaStringToUTF8(env, jjson);
    base::SequencedTaskRunner::GetCurrentDefault()->PostTask(
        FROM_HERE, base::BindOnce(
                       [](std::string json) {
                         if (!Engine::Get()->window(1)) {
                           return;
                         }
                         hooks::Args args;
                         args.Int(1);
                         args.Str(std::move(json));
                         hooks::Fire(PB_EVENT_SHELL_MESSAGE, args);
                       },
                       std::move(json)));
  }

  // When the GPU process dies, the next one never draws to the surface the dead one
  // drew to: the window kept its last frame for good, though pages and the shell went on.
  // A new surface, as Chrome's CompositorView makes, brings drawing back.
  void BrowserChildProcessKilled(
      const content::ChildProcessData& data,
      const content::ChildProcessTerminationInfo& info) override {
    if (data.process_type == content::PROCESS_TYPE_GPU && attached()) {
      compositor_->SetSurface(nullptr, false, nullptr);
      Java_BrowserWindow_recreateSurface(AttachCurrentThread(), java_);
    }
  }

 private:
  // Whether an extension's popup was open, which this closes.
  bool ClosePopup() {
#if BUILDFLAG(PB_EXTENSIONS)
    if (Extensions::Get() && Extensions::Get()->popup_contents()) {
      Extensions::Get()->ClosePopup();
      return true;
    }
#endif
    return false;
  }

  // A phone's window fills the screen and never moves, which is what full screen means to the
  // window manager: nothing drags. There are no window buttons and the corners are square.
  void ReportState() {
    if (on_state_ && !size_.IsEmpty()) {
      on_state_.Run({.size = size_,
                     .controls = gfx::RectF(),
                     .corner_radius = 0,
                     .full_screen = true});
    }
  }

  ScopedJavaGlobalRef<jobject> java_;
  scoped_refptr<cc::slim::SolidColorLayer> root_;
  std::unique_ptr<content::Compositor> compositor_;
  raw_ptr<content::WebContents> shown_ = nullptr;
  gfx::SizeF size_;
  base::RepeatingCallback<void(const Window::State&)> on_state_;
  int surface_format_ = 0;
};

namespace {
BrowserWindow* g_browser_window = nullptr;
}  // namespace

static int64_t JNI_BrowserWindow_Start(JNIEnv* env,
                                       const JavaRef<jobject>& obj,
                                       const JavaRef<jobject>& jwindow_android,
                                       int64_t go_table,
                                       int64_t process_age_ms,
                                       const JavaRef<jstring>& jblocked_hosts,
                                       jboolean skip_welcome,
                                       float font_scale) {
  // Before the first page is made, so none starts at another size.
  Engine::SetFontScale(font_scale);
  SetGo(reinterpret_cast<const PBGoCalls*>(go_table));
  timeline::Start(ProfileDir(), base::Milliseconds(process_age_ms));
  g_browser_window = new BrowserWindow(
      env, obj, ui::WindowAndroid::FromJavaWindowAndroid(jwindow_android));
  BrowserMainParts::Get()->StartApp(
      base::android::ConvertJavaStringToUTF8(env, jblocked_hosts),
      skip_welcome);
  return reinterpret_cast<intptr_t>(g_browser_window);
}

// An activity comes to an app that started for a push, with Go running and no window
// (push_android.cc): the window, then what a start opens in it.
static int64_t JNI_BrowserWindow_Open(JNIEnv* env,
                                      const JavaRef<jobject>& obj,
                                      const JavaRef<jobject>& jwindow_android,
                                      float font_scale) {
  Engine::SetFontScale(font_scale);
  g_browser_window = new BrowserWindow(
      env, obj, ui::WindowAndroid::FromJavaWindowAndroid(jwindow_android));
  Go().open();
  return reinterpret_cast<intptr_t>(g_browser_window);
}

// A new activity takes over the window, when the app ran on with no screen for a download.
static int64_t JNI_BrowserWindow_Attach(JNIEnv* env,
                                        const JavaRef<jobject>& obj,
                                        const JavaRef<jobject>& jwindow_android,
                                        float font_scale) {
  Engine::SetFontScale(font_scale);
  g_browser_window->Attach(env, obj, ui::WindowAndroid::FromJavaWindowAndroid(jwindow_android));
  if (Engine::AppWindow* window = Engine::Get()->window(1)) {
    window->window->Reattach();
  }
  return reinterpret_cast<intptr_t>(g_browser_window);
}

struct Window::Impl {
  uint32_t frame_rgb = 0;
  uint32_t frame_rgb_dark = 0;
  uint32_t page_rgb = 0;
  uint32_t page_rgb_dark = 0;
  bool frame_bars = false;
  int foot_rgb = -1;
  bool has_frame = false;
  int theme = -1;
  // The last layout, which SetPages hands Java with the page.
  Layout layout;
  // The shell's page, while the shell is one; null for a native shell.
  raw_ptr<content::WebContents> shell = nullptr;
  raw_ptr<content::WebContents> shown = nullptr;
  // What a new activity's views are given again (Reattach): the native shell's id, while
  // the shell is one, every page, and the last placing.
  std::string native_shell;
  std::vector<raw_ptr<content::WebContents>> pages;
  std::vector<double> regions;
  gfx::RectF page;
};

// A phone's one window never closes, nor stops being the one in front, nor is minimised.
Window::Window(base::RepeatingClosure on_close_asked,
               base::OnceClosure on_close,
               base::RepeatingClosure on_key,
               base::RepeatingCallback<void(bool)> on_minimised)
    : impl_(std::make_unique<Impl>()) {
  CHECK(g_browser_window);
}

Window::~Window() = default;

// A phone has one window, so there is never another to place it near.
void Window::PlaceNear(Window* other) {}

// Android put the activity's window on screen before content started.
void Window::Show() {}

// With no activity there is nothing on screen to close.
void Window::Close() {
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_close(AttachCurrentThread(), g_browser_window->java());
}

// A phone shows no window title.
void Window::SetTitle(const std::u16string& title) {}

void Window::SetShellContents(content::WebContents* contents) {
  impl_->shell = contents;
  g_browser_window->SetShell(contents);
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_setShell(AttachCurrentThread(), g_browser_window->java(),
                              contents->GetJavaWebContents());
}

void Window::SetNativeShell(const std::string& id) {
  impl_->native_shell = id;
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_setNativeShell(env, g_browser_window->java(),
                                    base::android::ConvertUTF8ToJavaString(env, id));
}

// With no activity, the native shell's next one asks Go for a snapshot (ready), so nothing
// sent meanwhile is missed.
void Window::SendToNativeShell(const std::string& json) {
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_receiveShell(env, g_browser_window->java(),
                                  base::android::ConvertUTF8ToJavaString(env, json));
}

void Window::FocusNativeShell() {
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_focusNativeShell(AttachCurrentThread(), g_browser_window->java());
}

void Window::RemoveShell() {
  if (impl_->shell) {
    g_browser_window->RemoveShell(impl_->shell);
    impl_->shell = nullptr;
  }
  impl_->native_shell.clear();
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_removeShell(AttachCurrentThread(), g_browser_window->java());
}

void Window::AddPageContents(content::WebContents* contents) {
  impl_->pages.push_back(contents);
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_addPage(AttachCurrentThread(), g_browser_window->java(),
                             contents->GetJavaWebContents());
}

void Window::RemovePageContents(content::WebContents* contents) {
  if (impl_->shown == contents) {
    impl_->shown = nullptr;
  }
  std::erase(impl_->pages, contents);
  g_browser_window->RemovePage(contents);
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_removePage(AttachCurrentThread(), g_browser_window->java(),
                                contents->GetJavaWebContents());
}

#if BUILDFLAG(PB_EXTENSIONS)
void Window::SetPopupContents(content::WebContents* contents,
                              const std::string& id,
                              const std::string& name,
                              const std::string& icon) {
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_showPopup(env, g_browser_window->java(),
                               contents->GetJavaWebContents(),
                               base::android::ConvertUTF8ToJavaString(env, id),
                               base::android::ConvertUTF8ToJavaString(env, name),
                               base::android::ConvertUTF8ToJavaString(env, icon));
  g_browser_window->SetPopup(contents);
}

void Window::SetPopupHeight(int dip) {
  if (g_browser_window->attached()) {
    Java_BrowserWindow_setPopupHeight(AttachCurrentThread(),
                                      g_browser_window->java(), dip);
  }
}

void Window::RemovePopupContents(content::WebContents* contents) {
  g_browser_window->RemoveShell(contents);
  if (g_browser_window->attached()) {
    Java_BrowserWindow_removePopup(AttachCurrentThread(), g_browser_window->java());
  }
}

// The one window's, for Chromium's file chooser; none is needed before it.
gfx::NativeWindow Window::native_window() const {
  return impl_->shown ? impl_->shown->GetTopLevelNativeWindow() : gfx::NativeWindow();
}
#endif

// The frame's band is the shell's own edge strips here: with square corners there is no curve
// for the window to draw over the page.
// Java places the page and ignores a stale one itself, so the pages always follow.
bool Window::SetLayout(Layout layout) {
  JNIEnv* env = AttachCurrentThread();
  if (!g_browser_window->attached()) {
    // Told again, whole, to the next activity (Reattach).
    impl_->has_frame = false;
    impl_->theme = -1;
    impl_->layout = std::move(layout);
    return true;
  }
  if (!impl_->has_frame || layout.frame_rgb != impl_->frame_rgb ||
      layout.frame_rgb_dark != impl_->frame_rgb_dark ||
      layout.page_rgb != impl_->page_rgb ||
      layout.page_rgb_dark != impl_->page_rgb_dark ||
      layout.frame_bars != impl_->frame_bars ||
      layout.foot_rgb != impl_->foot_rgb) {
    impl_->has_frame = true;
    impl_->frame_rgb = layout.frame_rgb;
    impl_->frame_rgb_dark = layout.frame_rgb_dark;
    impl_->page_rgb = layout.page_rgb;
    impl_->page_rgb_dark = layout.page_rgb_dark;
    impl_->frame_bars = layout.frame_bars;
    impl_->foot_rgb = layout.foot_rgb;
    Java_BrowserWindow_setFrameColor(env, g_browser_window->java(),
                                     static_cast<int32_t>(layout.frame_rgb),
                                     static_cast<int32_t>(layout.frame_rgb_dark),
                                     static_cast<int32_t>(layout.page_rgb),
                                     static_cast<int32_t>(layout.page_rgb_dark),
                                     layout.frame_bars, layout.foot_rgb);
  }
  if (layout.theme != impl_->theme) {
    impl_->theme = layout.theme;
    Java_BrowserWindow_setTheme(env, g_browser_window->java(), layout.theme);
  }

  impl_->layout = std::move(layout);
  return true;
}

// A phone shows one page at a time: the first the layout lists.
void Window::SetPages(const std::vector<Page>& pages) {
  JNIEnv* env = AttachCurrentThread();
  const Layout& layout = impl_->layout;
  const bool attached = g_browser_window->attached();
  if (!pages.empty() && pages.front().contents != impl_->shown) {
    impl_->shown = pages.front().contents;
    g_browser_window->ShowPage(impl_->shown);
    if (attached) {
      Java_BrowserWindow_showPage(env, g_browser_window->java(),
                                  impl_->shown->GetJavaWebContents());
    }
  }
  std::vector<double> flat;
  flat.reserve(layout.regions.size() * 5);
  for (const Region& r : layout.regions) {
    flat.push_back(r.rect.x());
    flat.push_back(r.rect.y());
    flat.push_back(r.rect.width());
    flat.push_back(r.rect.height());
    flat.push_back(static_cast<double>(r.area));
  }
  const gfx::RectF page = pages.empty() ? gfx::RectF() : pages.front().rect;
  impl_->regions = flat;
  impl_->page = page;
  if (!attached) {
    return;
  }
  Java_BrowserWindow_setLayout(env, g_browser_window->java(),
                               layout.viewport.width(), layout.viewport.height(),
                               page.x(), page.y(), page.width(), page.height(),
                               base::android::ToJavaDoubleArray(env, flat));
}

void Window::Reattach() {
  JNIEnv* env = AttachCurrentThread();
  const JavaRef<jobject>& java = g_browser_window->java();
  if (impl_->shell) {
    Java_BrowserWindow_setShell(env, java, impl_->shell->GetJavaWebContents());
  } else if (!impl_->native_shell.empty()) {
    Java_BrowserWindow_setNativeShell(env, java,
                                      base::android::ConvertUTF8ToJavaString(env, impl_->native_shell));
  }
  for (content::WebContents* contents : impl_->pages) {
    Java_BrowserWindow_addPage(env, java, contents->GetJavaWebContents());
  }
  if (impl_->shown) {
    Java_BrowserWindow_showPage(env, java, impl_->shown->GetJavaWebContents());
  }
  // The colours and theme are told again, as they are the first time.
  impl_->has_frame = false;
  impl_->theme = -1;
  Layout layout = impl_->layout;
  SetLayout(std::move(layout));
  const Layout& placed = impl_->layout;
  const gfx::RectF& page = impl_->page;
  Java_BrowserWindow_setLayout(env, java, placed.viewport.width(), placed.viewport.height(),
                               page.x(), page.y(), page.width(), page.height(),
                               base::android::ToJavaDoubleArray(env, impl_->regions));
}

void Window::ListenForState(
    base::RepeatingCallback<void(const State&)> on_change) {
  g_browser_window->ListenForState(std::move(on_change));
}

void Window::InstallPackage(const std::string& path) {
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_installPackage(env, g_browser_window->java(),
                                    base::android::ConvertUTF8ToJavaString(env, path));
}

void Window::ShareFile(const std::string& path, const gfx::RectF& anchor) {
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_shareFile(env, g_browser_window->java(),
                               base::android::ConvertUTF8ToJavaString(env, path));
}

void Window::ShareText(const std::string& text) {
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_shareText(env, g_browser_window->java(),
                               base::android::ConvertUTF8ToJavaString(env, text));
}

void CopyImageFile(const std::string& path) {
  if (!g_browser_window->attached()) {
    return;
  }
  JNIEnv* env = AttachCurrentThread();
  Java_BrowserWindow_copyImage(env, g_browser_window->java(),
                               base::android::ConvertUTF8ToJavaString(env, path));
}

void Window::Minimize() {
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_minimize(AttachCurrentThread(), g_browser_window->java());
}

// A phone's window always fills the screen, so there is nothing to zoom or make full screen.
void Window::Zoom() {}

void Window::ToggleFullScreen() {}

void Window::SetSystemBarsHidden(bool hidden) {
  if (!g_browser_window->attached()) {
    return;
  }
  Java_BrowserWindow_setSystemBarsHidden(AttachCurrentThread(), g_browser_window->java(), hidden);
}

// Android runs one copy of the app, so no other copy hands over to bring it forward.
void Window::BringToFront() {}

// static
bool Window::HandleUnhandledKey(const input::NativeWebKeyboardEvent& event) {
  return false;
}

}  // namespace project_b

DEFINE_JNI(BrowserWindow)
