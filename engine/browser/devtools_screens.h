#ifndef PROJECT_B_ENGINE_BROWSER_DEVTOOLS_SCREENS_H_
#define PROJECT_B_ENGINE_BROWSER_DEVTOOLS_SCREENS_H_

#include <cstdint>

namespace content {
class WebContents;
}

namespace project_b {

class PageTab;

// Chromium's own developer tools for a tab, in a tab of ours (docs/devtools.md). The screens
// are the ones packed with the engine, at devtools://, and reach the tab inside the app: no
// port is opened. Go makes the tab one for tools, loads them there, and closes it with the
// tab they are for. The Mac only, so far.

// Makes tools, a new tab of ours, the one that shows web tab inspected's developer tools.
void MakeDevTools(PageTab* tools, PageTab* inspected);
// Whether contents is a tab for tools.
bool IsDevTools(content::WebContents* contents);
// Lets every tools' tab go of the page it is for, before the engine and the contexts go.
void DetachDevTools();

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_DEVTOOLS_SCREENS_H_
