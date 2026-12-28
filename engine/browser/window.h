#ifndef PROJECT_B_ENGINE_BROWSER_WINDOW_H_
#define PROJECT_B_ENGINE_BROWSER_WINDOW_H_

#include <memory>
#include <string>
#include <vector>

#include "base/functional/callback.h"
#include "base/memory/raw_ptr.h"
#include "base/time/time.h"
#include "build/build_config.h"
#include "project_b/engine/buildflags/buildflags.h"
#include "ui/gfx/geometry/point_f.h"
#include "ui/gfx/geometry/rect.h"
#include "ui/gfx/geometry/rect_f.h"
#include "ui/gfx/geometry/size.h"
#include "ui/gfx/geometry/size_f.h"
#include "ui/gfx/native_ui_types.h"

namespace content {
class WebContents;
}

namespace input {
struct NativeWebKeyboardEvent;
}

namespace project_b {

// A native window: the views of the pages it shows at the bottom, each where the layout
// says, the shell's view on top covering everything. Go's window manager describes how it behaves in one
// Layout; the window only follows it, and reports its State back.
class Window {
 public:
  // The title a window has while it shows no tab: before its first, and with none.
  static constexpr char16_t kTitle[] = u"Project B";

  // What a press inside a region does. Matches PBArea.
  enum class Area { kPage = 0, kShell = 1, kDrag = 2 };
  struct Region {
    gfx::RectF rect;
    Area area;
  };
  struct Layout {
    // The size the shell measured against. Page positions measured for an older
    // window size are ignored, and fresher ones follow because the resize made the
    // shell measure again.
    gfx::SizeF viewport;
    // In order: the first region that holds a point decides. None holds it: the page.
    std::vector<Region> regions;
    // The colour the window paints wherever nothing else does, before the shell's
    // first paint and wherever it lags a live resize, 0xRRGGBB, and the width in
    // points of the band it draws over everything around its edge, rounded with its
    // own corner radius, so the page's square corners never show at the curve.
    uint32_t frame_rgb;
    // The colour in its place while the window is dark: the same but while no colour is
    // picked, whose grey has a dark twin.
    uint32_t frame_rgb_dark;
    double frame_width;
    // Our own pages' background, light and dark: the window paints it under the pages, so
    // one of ours that has yet to draw shows it, not white or the frame.
    uint32_t page_rgb;
    uint32_t page_rgb_dark;
    // How the window's own parts are drawn: 0 as the system is, 1 light, 2 dark. Only
    // this window: pages keep following the system.
    int theme;
    // Android's navigation bar is the frame's colour too, as its status bar is.
    bool frame_bars;
    // That bar's colour otherwise, -1 for its own.
    int foot_rgb;
  };
  // A page the window shows, and where, in shell coordinates.
  struct Page {
    raw_ptr<content::WebContents> contents;
    gfx::RectF rect;
    int64_t tab;  // Its id, for the region outlines.
  };
  struct State {
    gfx::SizeF size;  // The content area.
    gfx::RectF controls;  // The window buttons, in shell coordinates; empty in full screen.
    double corner_radius;  // 0 in full screen.
    bool full_screen;
    // The window's frame on screen, y down from the top of the main screen.
    gfx::Rect bounds;
    bool minimised;
    bool zoomed;
  };

  // on_close_asked runs when the person presses the window's own close button, which leaves
  // it open: Close closes it. on_close runs when the window closes, on_key when it becomes the key window, and
  // on_minimised when it is minimised or comes back.
  Window(base::RepeatingClosure on_close_asked,
         base::OnceClosure on_close,
         base::RepeatingClosure on_key,
         base::RepeatingCallback<void(bool)> on_minimised);
  Window(const Window&) = delete;
  Window& operator=(const Window&) = delete;
  ~Window();

  // Puts the window, the same size as another, a little down and right of it. Call it
  // before Show.
  void PlaceNear(Window* other);
  // Puts the window on screen. Call it once SetLayout has been called.
  void Show();
  void Close();
  void SetTitle(const std::u16string& title);
#if BUILDFLAG(IS_LINUX)
  // The app the desktop takes the window to be of, by its desktop file's name.
  void SetAppId(const std::string& app);
#endif
  // Offers the file at path to the system's share sheet, anchored on anchor, in shell
  // coordinates: Android's chooser, or the Mac's sharing picker beside it.
  void ShareFile(const std::string& path, const gfx::RectF& anchor);
  // Offers text, such as a link, to Android's chooser; nothing on the Mac, whose menus
  // don't offer it.
  void ShareText(const std::string& text);
#if BUILDFLAG(IS_ANDROID)
  // Android's views need the Java WebContents, which a native view can't lead back to.
  void SetShellContents(content::WebContents* contents);
  // A native shell (docs/native-shell.md): the platform's own views for the shell id, in
  // the shell's place over the pages, speaking the shell's messages through the window.
  void SetNativeShell(const std::string& id);
  void SendToNativeShell(const std::string& json);
  void FocusNativeShell();
  // Takes the shell out of the window, a page's or the native one, before another comes.
  void RemoveShell();
  void AddPageContents(content::WebContents* contents);
  void RemovePageContents(content::WebContents* contents);

  // Opens Android's package installer for the APK at path, where the user confirms.
  void InstallPackage(const std::string& path);
  // A new activity's views take the window over, after the last one went while a download
  // ran (BrowserActivity): its shell, its pages, the shown one and the layout again.
  void Reattach();

#else
  void SetShellView(gfx::NativeView view);

  // A page view leaves the window when its tab closes.
  void RemovePageView(gfx::NativeView view);
#endif

#if BUILDFLAG(PB_EXTENSIONS) && BUILDFLAG(IS_ANDROID)
  // A popup's page, in a sheet over the shell and the page that says whose it is. A press
  // beside it closes it, as the back key does.
  void SetPopupContents(content::WebContents* contents,
                        const std::string& id,
                        const std::string& name,
                        const std::string& icon);
  // How tall the page would be. The sheet is, as far as there is room.
  void SetPopupHeight(int dip);
  void RemovePopupContents(content::WebContents* contents);
  // For Chromium's file chooser.
  gfx::NativeWindow native_window() const;
#elif BUILDFLAG(PB_EXTENSIONS)
  // A popup floats over the shell and the page, under an anchor rectangle given in
  // shell coordinates: its right edge on the anchor's, kept inside the window. Presses
  // inside it are its own. Calling SetPopupView again moves or resizes it.
  void SetPopupView(gfx::NativeView view,
                    const gfx::RectF& anchor,
                    const gfx::Size& size);
  void RemovePopupView(gfx::NativeView view);
  // Development only, for the driver: where the popup is, in shell coordinates, or
  // empty when there is none.
  gfx::RectF popup_bounds() const;
#endif

  // Returns whether the layout was measured for the window's size now, so the pages
  // can be placed.
  bool SetLayout(Layout layout);
  // Shows these pages, each where it says, and hides every other the window holds.
  void SetPages(const std::vector<Page>& pages);
#if !BUILDFLAG(IS_ANDROID)
  // The window holds its pages unseen until its shell has drawn the layout that places
  // them, so no page shows on the bare window before the shell around it: ShowPages fades
  // them in, and HidePages holds them again at once, while a shell that went is replaced.
  // Held pages are placed, and draw, as shown ones do.
  void ShowPages();
  void HidePages();
#endif

  // Reports the window's state now and whenever it changes.
  void ListenForState(base::RepeatingCallback<void(const State&)> on_change);

  // What the window buttons do: minimise, and zoom and full screen go in or out.
  void Minimize();
  void Zoom();
  void ToggleFullScreen();
  // Hides a phone's status and navigation bars while a page fills the screen, and shows
  // them again after. Nothing on the Mac, where the window itself goes full screen.
  void SetSystemBarsHidden(bool hidden);
  // Brings the window to the front and makes the app the active one, as when another
  // copy started on this profile hands over to this one.
  void BringToFront();

  // A key none of our pages used goes to the menu bar, which is the app's, not a window's.
  static bool HandleUnhandledKey(const input::NativeWebKeyboardEvent& event);

#if !BUILDFLAG(IS_ANDROID)
  // The window's frame on screen, y measured down from the top of the main screen, and
  // its state, as Chrome's views report and change them on a Mac
  // (ui/views/widget/native_widget_mac.mm): maximised is AppKit's zoomed, and Restore
  // leaves full screen, the Dock and zoom alike. For DevTools' Browser domain.
  gfx::Rect GetBounds() const;
  void SetBounds(const gfx::Rect& bounds);
  bool IsMinimized() const;
  bool IsMaximized() const;
  bool IsFullscreen() const;
  void Maximize();
  void SetFullscreen(bool fullscreen);
  void Restore();
  // Puts the window into a PBWindowMode from whatever it is in now. Leaving full screen
  // for the Dock or zoom waits for macOS to finish leaving it.
  void SetMode(int mode);

  // A click the OS made at this time, at this point in the window's own coordinates, is
  // about to be delivered. One the shell will get goes on the timeline, as "input.click".
  void NoteClick(const gfx::PointF& in_window, base::TimeTicks made);

  gfx::NativeWindow native_window() const;
  // Development only, for the driver.
  // Makes the window say it is the key window, or stop saying so.
  void ForceKeyForDriver(bool key);
  // Whether the window moves itself from a press at this point in its own coordinates, y
  // from the bottom: a drag area below the title bar, where the window server never
  // moves the window by itself.
  bool MovesFromApp(const gfx::PointF& in_window) const;
  size_t ignored_stale_bounds() const;
  // The layout's regions the window holds now, which decide who gets each press.
  std::vector<Region> regions() const;
  // The colour the window painted when Show put it on screen, 0xRRGGBB.
  uint32_t shown_rgb() const;
#endif

 private:
  struct Impl;
  std::unique_ptr<Impl> impl_;
};

// Puts the image file at path on the system's clipboard: Android's, as a content URI;
// nothing on the Mac, whose menus don't offer it.
void CopyImageFile(const std::string& path);

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_WINDOW_H_
