# Developer tools and remote debugging

The app opens Chrome's DevTools endpoint the way Chrome does, at the Chromium in `CHROMIUM_VERSION`, so tools built for
Chrome drive it unchanged: Google's ChromeDriver, Puppeteer, anything speaking CDP. We
invent nothing here; where we differ from Chrome it is said below, with the reason.
`tools/drive_chromedriver.py` proves it with the ChromeDriver of that version, which
`tools/fetch-test-tools.sh` fetches. The rest of
what developer tools could be here is in [research/devtools.md](research/devtools.md).

## The tools' tab

View › Developer › Developer Tools, Option+Cmd+I, opens Chromium's own tools for the tab in
front, on the Mac, in a tab of ours in a split on its right. The owner, 2026-12-28: "why cannot we
use a devtool as a tab and just split them and keep them in one groups like any other tab.. that
way devtools is just a tab which has selected a tab for the devtooling and that tab can change the
urls and its still foloows it". Before that they were in a window of their own (2026-12-26).

- **Go** has one fact more on the tab, `Tools`, the tab it is for (`core/tabs/tools.go`). All else
  is what every tab has: it is in that tab's workspace and group, and can be dragged, split, moved
  and closed. Chromium's own docking is not used.
- **It follows its tab** from page to page, is named after it ("Tools: " and its title, or the
  name it was given), and closes with it, wherever it is.
  Closed alone, the tab gets the room. Taken to another window, or to a workspace that shares its
  sites, the tab has its tools beside it there; where its page opens again as a new tab, they
  close with the old one.
- **Reload in it reloads the page,** by the key, the bar's button and the tab's menu, as in Chrome;
  the tools stay.
- **Asked for again,** the tools' tab already open for that tab is shown, in its own window. That is
  a shortcut and no rule: Duplicate Tab makes a second, and both work.
- **Not kept.** They don't come back after a restart, nor in Recently Closed.
- **The engine** makes that tab (`create_tools`) and carries the messages between the screens and
  the page (`engine/browser/devtools_screens.cc`). The screens are the ones packed with the app, at
  `devtools://devtools/`, in our own pages' context, and reach the tab inside the app. No port is
  opened.
- **Who can reach them.** A web tab, an extension's page included, finds nothing at that address,
  and Go lets no tab but the tools' own go there, and theirs go nowhere else: any other address in
  it opens as a web tab beside. The connection goes only to the packed screens in a tab the engine
  made for tools. A site can't take the key. Extensions don't see the tab, as any of ours.
- **Inspect**, the last row of a page's own menu, opens them on what was pressed, or shows it in
  those open. The engine remembers the frame and the place of a tab's last menu, and content does
  the rest (`DevToolsAgentHost::InspectElement`). Our own pages have no such row, and no tools.
- **Colours:** Chromium's plain ones, light or dark as the app is. The screens ask for the
  browser's at `devtools://theme/colors.css` and draw no theme until something answers.
- **A tab with them open** doesn't go to sleep (`tab_sleep.cc`).
- **Closing:** as the screens let go of their tab, content asks what each page is, so they do it
  while their own page is still whole (`WebContentsDestroyed`), and all at once as the app ends.
- **With another engine** the tab, its split, group and key stay as they are; the screens and their
  connection to the page are Chromium's.

Not built: the phone-size preview, which needs Chromium's docking; saving a file from them, their
settings after the app quits, their zoom, Linux and the phone.

The messages follow content_shell's `shell_devtools_bindings.cc`, which each Chromium bump
compares ([chromium-upgrade.md](chromium-upgrade.md)). `tools/drive_first_app.py devtools` checks
the tab in the real app, and that no page, typed address, saved session or other app's link gets the
tools at their address; `tools/drive_extensions.py tools_address` checks an extension.

## Switches

| Switch | What it does | Chrome's source |
|---|---|---|
| `--user-data-dir=<dir>` | The profile folder, used as it is. It never enters the profile list, so `--profile` (a listed profile's id) and `--root` don't apply. | `chrome_paths` |
| `--remote-debugging-port=N` | Listens on `127.0.0.1:N`, or `[::1]:N` if that fails. `0` lets the system pick and writes `DevToolsActivePort` (port, then the browser target's path) into the profile. Prints `DevTools listening on ws://...` on stderr. | `chrome/browser/devtools/remote_debugging_server.cc` |
| `--remote-debugging-pipe` | CDP over fds 3 and 4. The app closes when the pipe does. | same |
| `--remote-allow-origins=<list>` | Which `Origin` headers may open a WebSocket. Content checks it, and the `Host` header too. | `content/browser/devtools/devtools_http_handler.cc` |

Without either debugging switch nothing listens, in every build, as in Chrome. With
one, it opens on any profile, the default `~/.project-b/default` included. Chrome 136
and later refuse the default profile; we add no check of our own (the reference browser
doesn't refuse it either, below).

`GetProduct` answers `Chrome/<CHROMIUM_VERSION>` (`Chrome/158.0.8127.89` today), as Chrome does. `/json/version` and
`Browser.getVersion` show it and ChromeDriver reads the version from it. It also reaches
`chrome://gpu` and the GPU process. It is not the user agent: pages still get
`GetUserAgent`'s.

## Targets

- **Tabs** are what Chrome's tabs are: a `tab` target over a `page` target.
- **The shell** is no tab (`ShouldReportAsTabTarget` false) and its type is `other`,
  so ChromeDriver, which drives `page` targets, never picks it. It is otherwise an
  ordinary target: listed, and attachable like any frame. A tab for developer tools is the same. Chrome treats the frame of
  its own WebUI browser the same way, under the type `browser_ui`.
- **New targets**: `Target.createTarget` and `/json/new` open a tab the way a link with
  `target=_blank` does: the adapter makes it, Go hears of it before its first navigation
  (so the URL gate applies), shows it, and it loads. It opens in the window in front, and
  with `newWindow: true` in a window of its own, as Chrome's does. `background` is ignored and the tab comes to the
  front, as in content_shell; Chrome handles `background` in its own `Target` handler.
- **Close and activate**: `Target.closeTarget` runs the page's unload and then asks the
  tab's delegate to close it; `Target.activateTarget` asks it to show the tab, whose window comes to the front (Chrome's
  `ChromeDevToolsManagerDelegate::Activate`). Both cross to Go's tab manager
  (`PB_EVENT_CLOSE_REQUESTED` and `PB_EVENT_ACTIVATE_REQUESTED`), which decides. A page's own `window.close()` takes the same
  path, which closes the tab where Chrome would.

## The Browser domain

Content leaves four commands to the embedder. They are generated from Blink's protocol
the way content_shell's are (`engine/browser/protocol_config.json`) and answered as
Chrome's `chrome/browser/devtools/protocol/browser_handler.cc` answers them, in
`engine/browser/devtools_session.cc`:

| Command | Answer |
|---|---|
| `Browser.getWindowForTarget` | the id Go gave the window the tab shows in, and its bounds; none for a tab no window has shown yet |
| `Browser.getWindowBounds` | the frame in screen points, y down from the top of the main screen, and `normal`, `minimized`, `maximized` (AppKit's zoomed) or `fullscreen` |
| `Browser.setWindowBounds` | Chrome's rules: a state can't be combined with a rectangle, and `normal` first leaves full screen, the Dock or zoom |
| `Browser.close` | quits the app on a later task, every window at once |

## Our own commands

Commands named `ProjectB.*` are Go's. `devtools_session.cc` hands each one's method and
params, as JSON, to Go (`PB_EVENT_DEVTOOLS_COMMAND`), and Go's answer is the reply.
They let a test see and do what only Go knows. Any client of the port sends them as it
sends content's; ChromeDriver passes them through `goog:cdp`.

| Command | Answer |
|---|---|
| `ProjectB.getTabs` | `{tabs, active}`: the tabs as Go's tab manager has them, and the shown one's id |
| `ProjectB.isAllowedURL` `{url}` | `{allowed}`: whether policy lets a tab load it |
| `ProjectB.getTimeline` `{since}` | `{entries, last}`: the app's timeline as kept in memory ([logging.md](logging.md)), after the entry numbered `since`, or all of it. Each entry has `seq`, `t` in nanoseconds since process start, `kind`, `src`, and `name`, `text` or `dur` |
| `ProjectB.moveTab` `{tab, window, index}` | none: Go moves the tab to that place in the window's list, or with `window` 0 into a new window of its own ([windows.md](windows.md)) |
| `ProjectB.getWindows` | `{windows}`: each window's `id`, `bounds` (its frame on screen, y down from the top of the main screen), `state` (`normal`, `minimised`, `zoomed` or `fullScreen`) and `front` |
| `ProjectB.setWindowBounds` `{window, bounds}` | none: Go asks for the window's frame there |
| `ProjectB.panic` | none: it panics inside Go's hook, as a bug would, and the app crashes (see "Crashes" in `first-app.md`) |

A method Go doesn't have falls through to content, which says it wasn't found. The
commands live in `core/app/devtools.go`; adding one is a Go change only. They need no
switch of their own: the port is closed unless the app is started with it, and a client
of it can already drive the whole browser and crash it (`Browser.crash`).

## Not here

- Separate browser contexts (`Target.createBrowserContext`, Playwright's normal launch).
- `Browser.setContentsSize`, `setDockTile`, `executeBrowserCommand`.
- A page's own full screen (`requestFullscreen`), which ChromeDriver's Fullscreen Window
  uses on a non-headless Chrome: no tab hook takes the window to full screen yet.
- Chrome's refusal of the default profile, its enterprise policy
  `RemoteDebuggingAllowed`, the `chrome://inspect` approval mode, and tethering. Chrome also ignores `--remote-debugging-address` outside headless,
  and so do we.

## The reference browser

In the reference browser, at 155, `remote_debugging_server.cc` and `GetProduct` are Chrome's, unchanged. It
builds with Chromium branding, though, so `GOOGLE_CHROME_BRANDING` is off and it does
not refuse the default profile; neither do we.
