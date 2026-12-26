#ifndef PROJECT_B_ENGINE_BROWSER_DEVTOOLS_WINDOW_H_
#define PROJECT_B_ENGINE_BROWSER_DEVTOOLS_WINDOW_H_

#include <memory>
#include <string>

#include "base/functional/callback.h"

namespace content {
class WebContents;
}

namespace project_b {

// Chromium's own developer tools for a tab, in a window of their own (docs/devtools.md). The
// screens are the ones packed with the engine, at devtools://, and reach the tab inside the
// app: no port is opened. The Mac only, so far.

// Opens a tab's window, or brings the one it has forward. It goes with the tab.
void OpenDevToolsWindow(content::WebContents* inspected);
// Closes every one at once, before the engine and the contexts go.
void CloseDevToolsWindows();
// Draws their title bars for the app's theme, as Engine::theme has it.
void SetDevToolsTheme(int theme);
// The screens that have the keyboard, or null.
content::WebContents* FocusedDevTools();
// Whether contents is a window's screens.
bool IsDevToolsWindow(content::WebContents* contents);

// The native window around the screens: a plain one, with the system's title bar.
class DevToolsFrame {
 public:
  virtual ~DevToolsFrame() = default;
  // on_close runs once the person has closed it.
  static std::unique_ptr<DevToolsFrame> Create(content::WebContents* screens,
                                               base::OnceClosure on_close);
  virtual void SetTitle(const std::u16string& title) = 0;
  virtual void SetTheme(int theme) = 0;
  virtual void BringToFront() = 0;
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_DEVTOOLS_WINDOW_H_
