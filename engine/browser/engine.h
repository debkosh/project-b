#ifndef PROJECT_B_ENGINE_BROWSER_ENGINE_H_
#define PROJECT_B_ENGINE_BROWSER_ENGINE_H_

#include <cstdint>
#include <map>
#include <memory>
#include <string>
#include <vector>

#include "base/files/file_path.h"
#include "base/functional/callback.h"
#include "base/memory/raw_ptr.h"
#include "base/memory/weak_ptr.h"
#include "base/time/time.h"
#include "project_b/engine/abi/pb_abi.h"
#include "project_b/engine/browser/window.h"
#include "ui/gfx/geometry/rect_f.h"
#include "url/gurl.h"

namespace content {
class BrowserContext;
class SiteInstance;
class StoragePartition;
class WebContents;
}  // namespace content

namespace project_b {

class PageTab;
class ShellPage;

// What the Go core calls. It owns the tabs and the windows, and is the one place every
// call from Go comes through, so it's also where the main-thread rule is checked.
class Engine {
 public:
  // A tab a window's layout shows, and where, in shell coordinates.
  struct VisibleTab {
    int64_t tab;
    gfx::RectF rect;
  };

  // One of Go's windows, by Go's id for it: the native window, the shell page on it, and
  // the tabs it shows.
  struct AppWindow {
    explicit AppWindow(int64_t id);
    ~AppWindow();
    const int64_t id;
    std::unique_ptr<Window> window;
    // The shell's page, or none while the window shows a native shell, drawn by the
    // platform's own views (native_shell, docs/native-shell.md).
    std::unique_ptr<ShellPage> shell;
    bool native_shell = false;
    std::vector<VisibleTab> visible;
    // The visible tab whose page has, or last had, the keyboard here, or 0. The window
    // is titled after it.
    int64_t focused_tab = 0;
    // The tab Go gave the keyboard before the window showed it, or 0. The shell holds the
    // keyboard meanwhile, and the tab gets it from the layout that shows it.
    int64_t focus_waiting = 0;
    // Whether the phone's back key goes to the shell first (set_shell_back).
    bool shell_back = false;
#if !BUILDFLAG(IS_ANDROID)
    // Whether the window shows its pages: once its shell has drawn a layout that places
    // one, and not again from when the shell's document goes until the next one has.
    bool pages_shown = false;
    // The shell's documents so far, so a frame of one that has gone shows nothing.
    int shell_document = 0;
    // Whether the shell's frame with such a layout is awaited.
    bool awaiting_frame = false;
#endif
  };

  // Makes the profile's context, with Chromium's files in a folder of the profile's.
  using OpenProfileCallback =
      base::RepeatingCallback<content::BrowserContext*(const base::FilePath&)>;

  // Our pages (the shells, the picker, and the pages our own tabs show, such as settings)
  // load in pages_context, and the web tabs in the profile's context, which open_profile
  // makes when Go opens the profile. quit ends the app.
  Engine(content::BrowserContext* pages_context,
         OpenProfileCallback open_profile,
         base::RepeatingClosure quit);
  Engine(const Engine&) = delete;
  Engine& operator=(const Engine&) = delete;
  ~Engine();

  static Engine* Get();
  // Tells Go a page or a client opened a tab, which the adapter already made, in a window
  // of its own when new_window, and which workspace it is in. tapped is content's
  // user_gesture: a real tap, click or key reached the opener's page just before, which a
  // tab no page opened always has.
  static void TabOpened(int64_t opener,
                        int64_t tab,
                        const GURL& url,
                        bool foreground,
                        bool new_window,
                        bool tapped);

  // The table handed to Go. Lives as long as the process.
  static const PBEngineCalls* Calls();

  content::BrowserContext* pages_context() const { return pages_context_; }
  // The profile's context, or null before Go opens the profile.
  content::BrowserContext* browser_context() const { return browser_context_; }
  // A window by Go's id, or null for one that isn't open.
  AppWindow* window(int64_t id) const;
  // The theme Go's layouts ask for, 0 as the system is, 1 light, 2 dark: the pages'
  // preferred colour scheme follows it (ContentBrowserClient::OverrideWebPreferences).
  int theme() const { return theme_; }
  // Takes the theme a layout asks for, and has every page work out its colour scheme
  // again when it changed.
  void SetTheme(int theme);
  // Android's font size, 1 elsewhere: pages hear it as Chrome's do, as their font scale
  // factor (ContentBrowserClient::OverrideWebPreferences, docs/font-size.md). Set before
  // the engine starts, and again when it changes, when every page works out its
  // preferences again.
  static float font_scale();
  static void SetFontScale(float scale);
  const std::map<int64_t, std::unique_ptr<AppWindow>>& windows() const {
    return windows_;
  }
  // A tab by Go's id, or null.
  PageTab* tab(int64_t id) const;
  const std::map<int64_t, std::unique_ptr<PageTab>>& tabs() const {
    return tabs_;
  }
  // The window whose layout last showed a tab, or null when none has.
  AppWindow* WindowOf(int64_t tab) const;
  // A window's focused tab, or null when it shows none.
  PageTab* FocusedTab(const AppWindow* window) const;

  // Puts the tabs a window's layout lists in it, and tells each tab that comes or goes
  // that it is shown or hidden.
  void ShowTabs(AppWindow* window, std::vector<VisibleTab> tabs);
#if !BUILDFLAG(IS_ANDROID)
  // A window's shell document went: it crashed, reloaded, or another shell loaded. The
  // window's pages wait, unseen, until the next one has drawn a layout that places them.
  void ShellGone(int64_t window);
#endif
  // A tab's page took the keyboard; a tab's title changed.
  void TabFocused(PageTab* tab);
  void TabTitleChanged(PageTab* tab);

  void OpenProfile(const char* dir);
  // Makes window id with its page, chrome://<page>/, and puts it on screen with its first
  // layout, a little down and right of window near, or where a first window goes for 0.
  void CreateWindow(int64_t id,
                    int64_t near,
                    const std::string& page,
                    Window::Layout layout,
                    std::vector<VisibleTab> tabs);
  // Loads another page over the window: a shell's, the picker, or a native shell, whose
  // page is "native/<id>" and which the window makes as its platform's view.
  void SetWindowPage(int64_t window, const std::string& page);
#if BUILDFLAG(IS_LINUX)
  void SetWindowApp(int64_t window, const std::string& app);
#endif
#if BUILDFLAG(IS_ANDROID)
  // Makes a window's shell page again, the same page in a new one, whose renderer is a new
  // process: for a page whose renderer never attached (ShellPage::Watch).
  void RenewShell(int64_t window);
#endif
  // Ends the app, every window at once.
  void Quit();

  // Tab moves the keyboard out of a tab's page into its window's shell, and out of a
  // shell into its window's page.
  void FocusShellForTraversal(int64_t from_tab, bool reverse);
  void FocusPageForTraversal(int64_t window, bool reverse);

  // Makes a hidden tab in a workspace, by Go's id for it: "" is the profile's own storage.
  // Any other workspace is a storage partition of the profile's context, which the tab
  // keeps for its life, across every site it visits and every tab it opens.
  PageTab* CreateTab(const std::string& workspace, bool empty = false);
  // Makes a hidden tab of ours, in our pages' context: in no workspace, and one of ours for
  // its life.
  PageTab* CreateInternalTab();
  PageTab* CreateDocumentTab(std::string page);
  void SendToDocument(int64_t tab, const char* data, size_t length, bool binary);
  // Takes a WebContents content made for a page's window.open or link, or for an
  // extension's page, and makes it a hidden tab, in the workspace content made it in.
  PageTab* AdoptTab(std::unique_ptr<content::WebContents> contents);
  // The workspace a page is in, by the partition content made it in: Go's id for one, or
  // "" for the profile's own storage.
  std::string WorkspaceOf(content::SiteInstance* site) const;
  // The workspace a tab the engine makes on its own goes in, one a client of the
  // debugging port or an extension asks for: the first in the profile's list, as Go says.
  void SetFirstWorkspace(const std::string& workspace);
  const std::string& first_workspace() const { return first_workspace_; }
  // What an erase takes, PBErasure: the kinds (PBEraseKind) of storage stored since a
  // time (null for from the start), of the sites named, of every site but those kept, or
  // of every site; sites are registrable domains.
  struct Erasure {
    base::Time since;
    int32_t kinds = 0;
    std::vector<std::string> sites;
    std::vector<std::string> keep;
  };
  // Erases what the erasure says of a workspace's storage, once the tabs Go has just
  // closed are gone, and marks workspace.erased on the timeline when it is done. For "",
  // the profile's own storage, extensions' own data stays.
  void EraseWorkspace(const std::string& workspace, Erasure erasure);
  // What Quit erases first, in each of the workspaces, as Go last said.
  void SetQuitErasure(std::vector<std::string> workspaces, Erasure erasure);
  // A workspace's storage: the profile's own for "", null before the profile is open.
  content::StoragePartition* PartitionFor(const std::string& workspace);
  // Fires a notification's click event, for a site in any of workspaces.
  void ClickNotification(const std::string& id, const std::vector<std::string>& workspaces);
  // Counts what a workspace's storage holds, by host, for PB_EVENT_SITE_DATA.
  void ListSiteData(const std::string& workspace);
  void CloseTab(int64_t tab);
  bool AskToCloseTab(int64_t tab);
  bool AskUnsaved(int64_t tab);
  // from_app: a link another app sent, which a page may hand on to an app from (events.cc's
  // Chain), marked as Chrome marks an intent's, PAGE_TRANSITION_FROM_API.
  void LoadURL(int64_t tab, const char* url, bool from_app = false);
  void GoBack(int64_t tab);
  void GoForward(int64_t tab);
  // The tab's session history, for PB_EVENT_HISTORY_LISTED; a move to one entry of it.
  void ListHistory(int64_t tab);
  void GoToHistory(int64_t tab, int index);
  void Reload(int64_t tab);
  void ReloadBypassingCache(int64_t tab);
  void Stop(int64_t tab);
  void SetZoom(int64_t tab, double factor);
  double GetZoom(int64_t tab);
  int64_t DuplicateTab(int64_t tab);
  void Edit(int32_t command);
  void WriteClipboard(const std::string& text);
  // Delivers one message to the settings page a tab of ours shows.
  void SendToPage(int64_t tab, const char* json, size_t length);
  void CloseWindow(int64_t window);
  void FocusTab(int64_t window, int64_t tab);
  void FocusShell(int64_t window);
  // A press of the mouse in a window's shell page, which has the keyboard from then on.
  void ShellPressed(int64_t window);
  void SendToShell(int64_t window, const char* json, size_t length);

  // A tab's page, or null for an id that isn't a tab's.
  content::WebContents* Contents(int64_t tab) const;
  // A web tab's page, or null for an id that isn't a web tab's: what an extension may
  // reach by a tab's id. Our own tabs and documents are out of its reach.
  content::WebContents* WebTabContents(int64_t tab) const;

 private:
  // internal: a tab of ours, for our pages.
  PageTab* Add(std::unique_ptr<content::WebContents> contents,
               const std::string& workspace,
               bool internal = false);
  // done, when it has one, runs once the erase is done.
  void Erase(const std::string& workspace,
             const Erasure& erasure,
             base::OnceClosure done);
  // Ends the run loop, once.
  void QuitNow();
  // Whichever page has the keyboard: a shell or a tab's.
  content::WebContents* FocusedContents() const;
  void UpdateTitle(AppWindow* window);
  // The native window closed: Go hears, and the window's pages go with it.
  void WindowClosed(int64_t id);
  // Tells Go a window's state, now and whenever it changes.
  void ListenToWindow(int64_t id);
  // A minimised window's tabs are told they are hidden, and shown again when it comes
  // back.
  void WindowMinimised(int64_t id, bool minimised);
#if !BUILDFLAG(IS_ANDROID)
  // Shows a window's pages once its shell has drawn the layout that just placed them.
  void ShowPagesOnceDrawn(AppWindow* window);
  void ShellDrew(int64_t window, int document, bool drawn);
#endif

  const raw_ptr<content::BrowserContext> pages_context_;
  const OpenProfileCallback open_profile_;
  raw_ptr<content::BrowserContext> browser_context_ = nullptr;
  const base::RepeatingClosure quit_;
  // The erase a quit runs first, and how long it waits for it at most.
  static constexpr base::TimeDelta kQuitEraseWait = base::Seconds(5);
  std::vector<std::string> quit_workspaces_;
  Erasure quit_erasure_;
#if !BUILDFLAG(IS_ANDROID)
  bool quitting_ = false;
#endif
  bool quit_done_ = false;
  std::map<int64_t, std::unique_ptr<AppWindow>> windows_;
  int theme_ = 0;

  std::map<int64_t, std::unique_ptr<PageTab>> tabs_;
  int64_t next_tab_ = 1;
  std::string first_workspace_;
  // A shell's frame drawn as the engine goes, its windows and their shells with it, shows
  // nothing.
  base::WeakPtrFactory<Engine> weak_factory_{this};
};

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_ENGINE_H_
