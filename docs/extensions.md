# Chrome extensions

Project B runs Chrome's Manifest V3 extensions on the Mac. They are on unless the
Extensions flag is turned off (Settings, Flags; [flags.md](flags.md)). On Android they are off
until turned on ([On a phone](#on-a-phone)). Linux's builds have none: `tools/build.sh linux`
leaves them out unless `WITHOUT` says otherwise.

> Sudipta, 2026-12-23: "Also we can switch chrome extension on by default they have been
> working fine". Until then the flag was off by default.

This is the design as built. The research behind it is in
`project-b-research/chrome-extensions.md` and `chrome-extensions-reassessment.md`.

    tools/fetch-extensions.sh                     # six real packages into .tools/extensions/
    tools/pack-test-extension.py                  # ours, packed into the same folder
    (cd core && go run ./cmd/extstore -dir ../.tools/extensions)    # the mock store, on 127.0.0.1:8766
    tools/build.sh                                # extensions are in the build by default
    build/pb/project_b

The store is a website. Started like that, the store is the Chrome Web Store: visit
`chromewebstore.google.com` and press "Add to Chrome". To make the mock store the store:

    build/pb/project_b --pb-unsigned-store --apps-gallery-url=http://127.0.0.1:8766 \
        --apps-gallery-download-url=http://127.0.0.1:8766/download/%s

and visit `http://127.0.0.1:8766/`.

What works today, in the real app: uBlock Origin Lite installs from the real Chrome Web Store's
page, and it and the test extension from the mock store's page, each with the prompt; uBlock Origin Lite blocks, and shows its count on its button;
content scripts, service workers, messaging both ways and `chrome.storage` run; Fonts Ninja opens its panel; buttons pin and unpin;
popups open, size themselves and take clicks; Load unpacked and a local `.crx` install; and all
of it is there again after a restart.

`chrome.storage.sync` keeps what it is given in the profile, with Chrome's limits, as Chrome does for
a person who isn't signed in. It goes to no other device. `chrome.storage.managed`, a company's
settings, isn't there: asking for it answers an error.

`chrome.webNavigation` tells an extension with that permission each step of every load in a web
tab, frame by frame, as Chrome's does: the permission is worded as seeing the sites you visit. It
says nothing of our own pages or of another extension's, and `onTabReplaced` never comes, as no
tab here takes another's place.

`chrome.contextMenus` puts an extension's items in a page's menu, after ours, by Chrome's rules for
what each is for. An extension has one row: its only item, or its name with its items under it. Our
menus open one submenu, so an item two levels down is in it as "Parent › Item"; in Curve and Miniflux
the submenu takes the menu's place, under a row that goes back. The items are kept in the profile, in
`extension-menus.json`, as an extension makes them once, when it is installed or updated. Items for
the extension's button (`action`) or for a tab (`tab`) are taken and not shown, as neither has a menu
an extension can add to, and each item needs an id, as Chrome asks of one with a service worker.

`chrome.notifications` shows an extension's notifications on the system, under the extension's name,
by Chrome's rules (`core/extensions/chromeapi/notifications.go`). macOS draws a title, a line under
it, a text and buttons, so a list and a progress go in the words, the first two buttons show, and an
icon or an image isn't drawn; Chrome names the extension nowhere on a Mac. The question before adding
one that can says "Show notifications", and its details in Settings have a switch, on at first: off,
what it showed goes, and it is told, as Chrome tells it. A press goes to the extension alone, also
one that starts the app, which waits until the extension has loaded. macOS's own setting for the
app's notifications comes before all of it.

## The layers

Three layers, and each knows only the one below it.

1. **The runtime is Chromium's `//extensions`, unmodified, inside `engine/`.** It loads
   extensions, runs their service workers and content scripts, and implements the APIs that are
   about the platform: `runtime`, messaging, `storage`, `scripting`, `declarativeNetRequest`,
   `webRequest`, `alarms`, `offscreen`, `permissions`, `i18n` and the rest of
   `extensions/browser/api`. Our embedder for it is `engine/extensions/`.
2. **The APIs about the browser itself are answered in Go**: `tabs`, `windows`, `action`,
   `commands`, `contextMenus` and `notifications`. Chrome implements these in `//chrome`, against its own `Browser` and tab strip,
   which we don't have. Ours are in `core/extensions/chromeapi`, against Go's tabs and window.
3. **The shell draws all extension UI from Go's state**: the toolbar buttons, the puzzle menu,
   the extension manager in settings, the install prompt. The one thing it doesn't draw is an
   extension's popup, which is a page of the extension in a view the engine owns.

Go never sees a Chromium type. Everything shaped by Chrome's API is in one Go package,
`chromeapi`. A Gecko engine could not run these packages (Firefox has no extension service
workers), so nothing is built for it; what would carry over is the store client, the install
decision, the buttons' state and the shell UI.

## The engine interface

`engine.Extensions` in `core/engine/extensions.go`, beside `engine.Engine`. It is engine-neutral:

| Go asks | What it does |
|---|---|
| `InstallExtension(path)` | Installs a package file. The engine asks first, with `ExtensionInstallPrompt`, and Go answers with `AnswerInstallPrompt`. `ExtensionInstallDone` says how it ended |
| `CheckExtensionUpdates()` | Brings the extensions from the store up to date, with no prompt ([Updates](#updates)) |
| `InstallExtensionFromStore(id)` | Fetches the store's package of an extension by its id and installs it as `InstallExtension` does, with the same prompt. `ExtensionInstallDone` has the id as its path. Import uses it (below) |
| `LoadUnpackedExtension(dir)` | Loads an extension from its folder, with no prompt |
| `UninstallExtension`, `SetExtensionEnabled`, `Extensions()` | Remove, turn on or off, list |
| `SetUserScripts(id, on)` | Lets an extension that runs scripts the person gives it (the `userScripts` permission) run them. Off until the person turns it on, in its details in Settings, as in Chrome |
| `DispatchExtensionEvent(id, event, args)` | Fires an event such as `tabs.onUpdated` in one extension |
| `OpenExtensionPopup(window, id, url, anchor)`, `CloseExtensionPopup()` | Shows a page of the extension in a view of its own under a rectangle of the window whose button was pressed |
| `ChoosePath(window, kind)` | Asks the user for a folder or a package file, in Chromium's own file dialog on the window that asked |

| The engine tells Go | When |
|---|---|
| `ExtensionsChanged` | The installed set, or what the engine says about one extension, changed |
| `ExtensionInstallPrompt`, `ExtensionInstallDone` | An install wants an answer; an install or a load ended |
| `ExtensionCall(extension, name, args, tab)` | An extension called one of the browser's own APIs. Go answers with a JSON result or an error |
| `ExtensionBlockedCount(id, tab, count)` | An extension's rules blocked requests in a tab, and it asked to show the count |
| `ExtensionPopupClosed`, `PathChosen` | The popup went away; the user picked a path, or nothing |

**The engine remembers what is installed.** `//extensions` keeps its own state in the profile,
under `chromium/`: `extension-prefs.json` (what is installed, each manifest, granted
permissions), the `Extensions/` folder (the unpacked packages, by id and version), and its
LevelDB stores for `chrome.storage`, rules and scripts. Go keeps no second list: it asks.
Go's own part is `extensions.json` in the profile: the store's address and which buttons are
pinned.

Across the C boundary this is `engine/abi/pb_extensions_abi.h`: a second table of calls that
`PBEngineCalls` points at, and seven events on the one `hook` call. Only a build with
extensions includes it.

## The embedder, `engine/extensions/`

`//extensions` asks its embedder about 75 questions through a handful of interfaces. For one
profile with no incognito, kiosk, guest or policy side, most answers are one line. It is about
3,400 lines of C++; Go's side is about 2,500 lines with its tests, and the shell's 670.

| File | What it is |
|---|---|
| `common/extensions_client.cc` | In every process: which APIs exist. The core ones, plus ours: the features files beside it, and Chrome's schema files for `tabs`, `windows`, `action` and `commands`, used where they are in the checkout |
| `renderer/content_renderer_client.cc` | In a renderer: hands content's hooks to `//extensions`' dispatcher, which makes the `chrome.*` bindings, runs content scripts and starts extension service workers. Project B had no renderer client before |
| `utility/content_utility_client.cc` | In a utility process: the unzip service that unpacking a package uses |
| `browser/extensions.cc` | The runtime as Go sees it: every call of `PBExtensionCalls` lands here. It makes `//extensions`' prefs and services for the profile, loads what is installed at start, installs through `CrxInstaller` and `UnpackedInstaller`, and is the registrar's delegate |
| `browser/extensions_browser_client.cc` | The main-process answers, and the small delegates: background pages, `chrome.runtime`, an extension's own pages |
| `browser/extension_system.cc` | The services `//extensions` expects one object to own: stores, the service worker and user script managers, quotas |
| `browser/content_hooks.cc` | The content hooks: an extension's pages in a process of their own, the `chrome-extension:` scheme's loader factories, the Mojo interfaces, and the place in front of the network that `declarativeNetRequest` and `webRequest` need. Each is for the profile's context only: our pages' context has no extensions |
| `browser/go_function.cc` | The one extension function, below |
| `browser/api_client.cc` | Which tab a message came from, the cookie store there is and its tabs, the count of blocked requests, and the store behind `chrome.storage.sync` |
| `browser/web_contents_observer.cc` | Per page: which extension a frame belongs to, and `chrome.scripting` in a tab |
| `browser/web_navigation.cc` | `chrome.webNavigation`, all of it: its events and its two functions are what the engine sees of a page's loads, so nothing of it goes to Go |
| `browser/popup.cc` | The popup: a page of the extension that sizes itself, in a view over the shell |

The tab and window ids `//extensions` sees are the engine's own, which are Go's.
**Extensions see the web tabs only.** Our own tabs, settings first, are in our pages'
context, which has no extensions, and Go leaves them out of every answer and event: no call
finds one, a tab's index counts the web tabs, a window whose active tab is ours has no
active tab an extension sees, a button pressed over one tells its extension nothing, and
`tabs.create` and `update` refuse an address of ours. The engine finds an extension only web
tabs by their ids (`Engine::WebTabContents`), as Chrome keeps its own pages out of reach
([windows.md](windows.md#our-own-pages-are-tabs-decided-2026-11-14)).
`chrome.windows` answers from Go's windows (`core/window`): each window's frame, state and
whether it is in front, its tabs, each with its index there, and one active tab per window.
"The current window" is the window of the caller's tab, or for a popup or a service worker
the window in front, which is also the last focused. Go's word for a window's state maps to
Chrome's: zoomed is `maximized`. Every window is a normal one: one created as a popup is a
normal window. Nothing is fired when the whole app loses focus, so `onFocusChanged` never
reports `WINDOW_ID_NONE`. A frame dragged across the screen fires `onBoundsChanged` each time
the engine reports it.

**What `//extensions` insisted on.** It would not start, or its installer
would not run, without each of these, so each exists with nothing behind it:

- a registry for the schemes an extension handles, which tells macOS nothing;
- a blocklist with no list, an install tracker and an install stage tracker (`extensions.cc`);
- the reporter its installers tell of each failure, without which the first one ends the app
  (`extensions.cc`);
- a policy client that allows everything, and a hold on the profile that holds nothing
  (`extensions_browser_client.cc`).

**One change outside the flag.** A crashed shell is now reloaded on a later task, not from
inside the notice that its process died. `//extensions` tracks renderers by process, and lost
the one started in between.

## The bridge to Go

**One function.** Every function of `tabs`, `windows`, `action`, `commands` and `downloads` is registered as
the same C++ class, `GoFunction`. It has no logic: the function's name, its arguments as a JSON
list, the calling extension and the tab the caller runs in go to Go in one `hook` crossing, and
Go's answer, a result or an error, goes back. The names come from Chrome's schemas at start, so
nothing lists them twice. A function Go doesn't have answers "… is not available in Project B",
as a call Chrome refuses does.

**Messages to a tab.** `tabs.sendMessage` and `tabs.connect` open a message channel, as
`runtime.sendMessage` does the other way, and never reach Go as calls. Chrome answers them in
its renderer code (`//chrome`); ours are `engine/extensions/renderer/tabs_hooks.cc`, and the
browser finds the tab by Go's id in `api_client.cc`.

**One event path.** Go fires `tabs.onCreated`, `onUpdated`, `onActivated`, `onRemoved` and
`action.onClicked` with `DispatchExtensionEvent`, one extension at a time, because what a tab
object holds depends on who reads it.

**A press gives the tab.** With `activeTab`, a press on the extension's button, or on its item in
a page's menu, lets it read that tab's address, run scripts there and take its picture, until the
tab goes to another site or closes. Go says so to the engine first (`PressExtension`), so what the
extension is then told of the tab has its address; Chromium's own granter keeps it, and the
press's event waits until every process knows. A shortcut's press will do the same, once
extensions have shortcuts.

**Asking for more.** `chrome.permissions.request`, after a press, opens our question over the
window, with what is new in our words, and Don't allow or Allow. Chromium asks only for what has a
warning text, so `ExtensionsClient::Messages` gives one for each name `NewPermissions` finds; what
Chrome gives without a warning is given here too. It never takes the place of another question: it is
answered no. What was allowed is in the engine's list of the extension from then on, so Go's rules
and Settings go by it, and is there after a restart. An extension turned off while it waits gets
nothing.

**The clipboard.** By Chrome's rules, in three places. `permission_features.json` has a rule for
`clipboardRead` and `clipboardWrite`: a permission with none is dropped without a word. In a page's
process, `ClipboardAccess` (`engine/extensions/renderer/content_renderer_client.cc`) says whether the
script running now may paste, or copy with no press. In the browser, `AllowWorkerWriteToClipboard`
lets a service worker copy with `clipboardWrite`; none can paste, as in Chrome.
The extension's process turns `navigator.clipboard` on for its worker.

**`chrome.extension`.** Its part in a page is Chrome's own file, built as it is
(`engine/BUILD.gn`), and the engine answers whether files and private windows are allowed.

**Whose tabs an extension sees.** A tab's address, title and icon go to an extension that has
the `tabs` permission, and to any other only while the tab is at one of its own pages or on a
site its `host_permissions` name, whatever path they give, as in Chromium: in every answer and
event, and `tabs.query` finds no tab by what the caller can't see. The sites its scripts run in
don't count, and files only for one loaded from a folder (`seesPage` in
`core/extensions/chromeapi`).

**A sleeping tab** ([sleeping-tabs.md](sleeping-tabs.md)) is `discarded: true` with the status
`unloaded`, in every answer, in `tabs.query` and in `tabs.onUpdated`, as in Chrome. One that wakes
goes to `loading`, never to `complete` before its page is there. A tab restored at start and not
shown yet is the same to us, so it is `discarded` too; Chrome has it `unloaded` alone (2026-12-28).
`tabs.discard`, by which an extension puts a tab to sleep, isn't there yet.

**A window always has a tab** ([windows.md](windows.md#every-window-has-a-tab-decided-2026-11-18)), as in Chrome: its last
tab closing, an extension's `tabs.remove` among the ways, closes the window, and is
`tabs.onRemoved` with `isWindowClosing` true, as for a tab that closed with its window.

What Go answers today:

| API | Functions |
|---|---|
| `tabs` | `get`, `getCurrent`, `query` (`url` by match pattern, `title` by `*` and `?`), `create` (into `windowId`), `duplicate`, `update` (`url`, `active`), `reload`, `remove`, `captureVisibleTab`, `detectLanguage` (as the app detected it on the device to offer a translation; "und" until then) |
| `windows` | `get`, `getCurrent`, `getLastFocused`, `getAll`, `create` (`url`, one or a list, or `tabId`, with `left`, `top`, `width`, `height`, `state`), `update` (`focused`, the frame, `state`), `remove`; the events `onCreated`, `onRemoved`, `onFocusChanged`, `onBoundsChanged`, and `tabs.onDetached` and `onAttached` for a tab moved between windows |
| `action` | `setTitle`, `getTitle`, `setBadgeText`, `getBadgeText`, `setBadgeBackgroundColor`, `getBadgeBackgroundColor`, `setBadgeTextColor`, `getBadgeTextColor`, `setPopup`, `getPopup`, `setIcon` (by `path` or `imageData`), `enable`, `disable`, `isEnabled`, `getUserSettings` |
| `commands` | `getAll` |
| `downloads` | `download` (`url`, http or https; `filename`, a path under the Downloads folder; `saveAs`; `conflictAction`), with the `downloads` permission. It answers the download's id in Go's own list at once, its row there from then, and a playlist's address is saved as the stream's MP4 ([video-streams.md](video-streams.md)). A method, headers or a body aren't taken yet, and the rest of the API, its events too, isn't there |

Two things cross differently, because only C++ can do them. `action.setIcon` names a file inside
the extension, so the engine reads it and gives Go the picture as a data: URL (an engine
function, below); or it passes a picture drawn on a canvas, which only the renderer can read,
so `engine/extensions/renderer/action_hooks.cc` makes it a PNG there. `tabs.captureVisibleTab`
asks Go which tab is showing, and the engine takes its picture if the extension may see the
page (all hosts, or `activeTab` and a press there). And the tab a
message's sender is in (`sender.tab`) is asked of Go by the engine itself, as `tabs.get` with no
extension.

## Adding an API

An API of the browser itself, one Chrome implements in `//chrome`, is answered in Go. Adding
one, say `bookmarks`, is three places, each holding only what is new:

1. **Its name** in `project_b_go_apis` in `engine/BUILD.gn`. That pulls in Chrome's schema,
   `chrome/common/extensions/api/bookmarks.json`, and registers each of its functions. One
   whose schema Chrome writes as WebIDL, as `downloads.webidl`, is named in
   `project_b_go_webidl_apis` too.
2. **Where it appears**, a row in `engine/extensions/common/api_features.json`, copied from
   Chrome's `_api_features.json`; and its permission in `permission_features.json` and
   `extensions_client.cc`, if it has one.
3. **Its functions**, in `core/extensions/chromeapi/bookmarks.go`: one
   `functions["bookmarks.get"] = func(a *API, c call) (any, error)` each, with `c.arg(i, &v)`
   for the arguments. A function left out answers "… is not available in Project B".

One whose schema's file has another name than the API, as `web_navigation.json`, is paired with it
in `project_b_go_api_files` too.

Adding a function to an API that is there is only step 3.

**A function that needs the engine.** Some functions need C++ for a part: reading a file of
the extension, taking a picture of a tab. Such a function is a subclass of `GoFunction`, in
`engine/extensions/browser/<api>_functions.cc`, declared in `engine_functions.h` and listed
in `kEngineFunctions` in `go_function.cc`. It does the engine's part and then calls `Ask`
with the arguments Go should see, so the decision stays in Go. `action.setIcon` and `tabs.captureVisibleTab` are two.

**A function that runs in the page.** A few never reach the browser as a function call:
Chrome answers them in the renderer, with a hooks delegate. Ours are in
`engine/extensions/renderer/`, registered in `api_provider.cc`; `tabs.sendMessage` is one.

## Installing: the store is a website

An extension is installed from a store's own page, as in Chrome. The page calls
`chrome.webstorePrivate`, an API `//extensions` implements and gives only to the store's origin:

1. "Add to Chrome" on the page calls `beginInstallWithManifest3` with the extension's id,
   manifest and icon. `//extensions` asks its embedder to show a prompt. Ours goes to Go, and
   the shell shows it over the page, with what it can do in words ([below](#what-an-extension-can-do-in-words)).
2. On yes the page calls `completeInstall`. `//extensions`' `WebstoreInstaller` downloads the
   package and hands it to `CrxInstaller`, which unpacks it in a sandboxed process, records it
   and loads it. The registry tells Go, which tells the shell.

**Which origins are a store.** `chromewebstore.google.com` has the API by `//extensions`' own
rule. One more origin can be named on the command line with `--apps-gallery-url`, which is
Chromium's own switch for testing a store (`extensions/common/webstore_override.cc`); we turn
its check on and copy the switch to renderers. That is how the mock store's page gets the API.
It names one origin, so there are at most two stores at once: Google's and that one.

**Where packages come from.** `WebstoreInstaller` builds one download address for every
install: Google's update endpoint, or the template in `--apps-gallery-download-url`. So with the
mock store's two switches, an install begun on Google's page would also be fetched from the mock
store. The app as it ships passes neither switch, and everything is Google's.

**The download** goes through content's `DownloadManager`, as in Chrome. It needed nothing from
us: with no download manager delegate, content saves to the path the installer forces (a
temporary file under the profile's `Webstore Downloads`), and the installer deletes it. No
other download behaves differently, and there is still no general download feature.

**What the store's page made us add**, each because the real page calls it or the installer
dereferences it: `chrome.management` with a delegate of ours (`management_delegate.cc`; the
page listens for installs and has a Remove button), an image decoder for the icon, the
browser's version in the download address (Google answers nothing without it), an install
verifier that is never started, a shared module service, and the prefs of an enterprise
banner the page asks about.

**By id, for Import.** Settings' Import brings a Chromium profile's extensions over by
installing each again from the store ([onboarding.md](onboarding.md#built)). With no
store page open there is no `webstorePrivate` call to begin it, and `WebstoreInstaller`
needs a web tab to download through, so `InstallExtensionFromStore` does the two halves
itself (`extensions.cc`): it fetches the package with the profile's own network, from the
same address `WebstoreInstaller` builds (the `--apps-gallery-download-url` template, or
the store's update address with `response=redirect`), into a temporary file, and hands it
to `CrxInstaller` held to the id asked for and marked as the store's, which deletes the
file after. The installer asks with the usual prompt; the extension manager answers yes
itself for an install Import queued, as the person ticked Extensions, and runs them one at
a time. The mock engine takes the package from a folder instead (`-store`, laid out as
`.tools/extensions` is).

A local `.crx` (Install package… in the extension manager) goes straight to `CrxInstaller`, which
asks with the same prompt. "Load unpacked" loads a folder, with no
prompt, as Chrome's does. The extension manager has a link that opens the Chrome Web Store in a
tab.

A store page's Remove button asks first, as Chrome's does: `//extensions` hands the question to
our management delegate, which asks through the install prompt marked as a removal, and removes
only on a yes. Remove in the extension manager removes at once.

**The Chrome Web Store's words.** The page says "Add to Chrome", and tells a browser that isn't
Chrome to switch. A style sheet the renderer adds to that page, and no other
(`content_renderer_client.cc`), makes the button read "Add to Project B" and "Remove from
Project B" and hides the banner. It is CSS only: it finds the button by the names the store's
markup gives it (a class and `jsname`), so it stops working, harmlessly, when Google renames
them. The extensions test checks it.

Removing an extension removes what it stored too: everything kept under its origin, its
`chrome.storage`, and for a packaged one its files.

**The mock store** is `core/cmd/extstore`, a separate small Go program on `127.0.0.1`. It serves
the folder `tools/fetch-extensions.sh` fills, `.tools/extensions/`, which git ignores:

- `GET /`: the store's page: the catalogue, with an "Add to Project B" button for each, which
  makes the same two `chrome.webstorePrivate` calls the Chrome Web Store's page makes.
- `GET /catalogue.json`: one entry per extension: id, name, version, description, size, package, icon.
- `GET /manifest/<id>`: an extension's manifest, which the page hands the browser.
- `GET /download/<id>`: its package, as `application/x-chrome-extension`, where the browser
  fetches it to install.
- `GET /crx/<id>_<version>.crx`: the package, byte for byte as fetched.
- `GET /icon/<id>.png`.
- `GET /update?x=id%3D<id>%26v%3D<version>%26uc`: gupdate XML in the Web Store's shape, which the update check reads.

It serves uBlock Origin Lite, Bitwarden, Okta, 1Password, Grammarly and Fonts Ninja, fetched from the Web
Store's public update endpoint, and one of ours: `tools/test-extension/`, a small Manifest V3
extension with an action popup, a content script, storage, tabs and messaging.
`tools/pack-test-extension.py [version]` packs it as a CRX3 into the store's folder, signed with
`tools/test-extension.pem`, a key that exists only so it keeps one id. Packing 1.0 and then 1.1
gives the store an update to offer. `tools/drive_extensions.py` packs 1.0 again before it
runs, so the store's copy is never older than the checks.

To keep the store up, build it and hand it to amarit:

    (cd core && go build -o ~/PW_TOOLS/project-b-ext/extstore ./cmd/extstore)
    amarit run -name pb-extstore ~/PW_TOOLS/project-b-ext/extstore -dir "$PWD/.tools/extensions"

## The build flag

Extensions is a build flag (`"build": true` in `core/flags/registry.json`), built in unless
`WITHOUT=extensions tools/build.sh`. What runs is then the Extensions flag's to say.
[flags.md](flags.md) describes both.

| Layer | Built in | Left out |
|---|---|---|
| GN: `project_b_extensions` (`engine/flags.gni`) | `engine/extensions/` is compiled and `//extensions` is linked; `BUILDFLAG(PB_EXTENSIONS)` guards the few calls into it from existing files | No dependency on `//extensions`, so nothing of it links |
| Go: build tag `extensions` | `core/extensions/`, and one tagged file each in `engine`, `mockengine`, `content`, `app`, `cmd/lib`, `cmd/dev`, `flags` | None of them is compiled |
| Shell: the `@extensions` alias | `shell/src/extensions/` | `shell/src/extensions-off/`, the same names with nothing in them |

Keep a build without extensions in its own folder (`WITHOUT=extensions OUT=out/noext`). The
sizes below are the Mac's.

Measured on the build Mac, same arguments otherwise (not official, `symbol_level = 0`):

| | Off | On |
|---|---:|---:|
| `libproject_b_content.dylib`, unstripped, bytes | 415,852,800 | 427,483,248 |
| Build steps for a full build | about 37,800 | about 42,500 |
| Full build, 32 cores | 53 min | 57 min |

So the flag adds 11.6 MB to the unstripped library. With the flag off, `nm` finds no symbol of
namespace `extensions` in the library, and the shell's files hold no extension UI. Switching the
flag in one folder rebuilds our own files and links again, under a minute, because the rest of
`//extensions` stays compiled.

## The UI

- **With none installed** the toolbar shows nothing of them (ux, 2026-12-23). The way in is
  Extensions, beside Settings in the menu bar and the shells' menus, which opens Settings at
  Extensions, or the Chrome Web Store's own page.
- **Toolbar.** Once one is installed, turned off or not, a puzzle-piece button opens a menu of
  the enabled extensions, each with a pin, or "All extensions are off".
  A pinned extension has its own button: icon, badge, and its popup under it. Pressing an
  unpinned one in the menu opens its popup under the puzzle button. "Manage extensions" opens
  settings at Extensions.
- **The popup** is a `WebContents` of its own in a native view over the shell, never a frame
  inside the shell. It takes the size its page lays out to (25 by 25 up to 800 by 600, as
  Chrome's), and closes on Escape, when the page closes itself, on a second press of its
  button, and on a press anywhere else. The engine closes it when the keyboard goes to a
  page. When the keyboard goes to the shell the engine leaves it, because only the shell knows
  whether the press was on the popup's own button: that press goes to Go, which closes the
  popup it finds open, and any other press in the shell asks Go to close it.
- **Settings, Extensions.** Installed: enable, pin, remove, and details (id, version, source,
  permissions, site access). "Load unpacked" and "Install package…" open Chromium's own file dialog.
  Store: a link that opens the Chrome Web Store in a tab.
- **The install prompt** is one dialog, and the shell alone draws it, over the window, whoever
  asked: a store's page, a package picked in Settings, or an update that wants more. It has the
  keyboard while it is up, and the page gets it back; closing that page closes it, as Escape does. A store page's Remove asks with the same
  dialog, as "Remove?".

## On a phone

The same engine code, Go and Settings page as the desktop's. What differs:

- **Off until turned on**, in Settings, Extensions: the same flag, whose default is off there
  (`core/flags/extensions_android.go`). It takes a relaunch, which the page offers.
- **The list** is a sheet behind the menu's Extensions row, in both Mobile shells: a row opens
  its extension, and the gear at its end opens Settings at that extension, where it is turned
  off or removed and has its options. There is no pin, as there is no toolbar.
- **The store** tells a phone to use a computer. So it always hears the desktop's user agent
  (`desktop_site::IsStore`), and its pages keep a phone's layout (`viewport_meta_enabled`).
- **A popup** opens in a sheet of the window's own, one for both shells
  (`engine/android/java/dev/projectb/browser/ExtensionSheet.kt`). Its head has the extension's
  icon and name, so no popup passes for a screen of ours. It is as tall as its page asks for
  (`EnablePreferredSizeMode`), up to 85% of the window, and nothing behind it is dimmed.
- **The package** of one being added stays out of Downloads, on every platform
  (`Downloads::OnDownloadCreated`): as a file of the person's it was copied to the phone's
  shared Downloads and left there.
- **One window:** an extension that opens one of its own, as Bitwarden's Pop out does, gets
  none, and nothing happens.
- **Not there yet:** an extension's items in a long press's sheet; keys for its commands; and
  the word right after adding one that doesn't fully work, or that the store took down, which
  only its row in Settings says.
- **Chromium** builds `//extensions` for Android with `enable_desktop_android_extensions`, none
  of its files changed; our build script sets one of its own flags for `//extensions/common`
  alone ([chromium-upgrade.md](chromium-upgrade.md), "Our patches").

## What an extension can do, in words

The question before an install or an update, and an extension's details in Settings, say what
its permissions let it do, never their names. `Words` in `core/extensions/words.go` makes the
lines; the words are ux's.

- The widest is first, and each thing is said once: one that reads every page isn't also said to
  see which are opened. An update's question says all that was added, covered or not, as it would
  be empty otherwise.
- Sites are every one it reaches, those its scripts run in too. Past three, two are named with how
  many more, and the line opens to them all. One as wide as every address under .com says so.
- A permission with no words is said as "Another permission: name".
- These are left out on purpose: `activeTab` (it gives nothing until a press), `alarms`, `background`, `contextMenus`, `cookies`,
  `declarativeContent`, `declarativeNetRequestWithHostAccess`, `devtools`, `dns`, `fontSettings`,
  `gcm`, `identity`, `idle`, `offscreen`, `power`, `publicSuffix`, `runtime`, `scripting`,
  `search`, `sidePanel`, `storage`, `system.cpu`, `system.display`, `system.memory`, `tts`,
  `unlimitedStorage`, `userScripts` and `webRequest` with its two companions. They reach nothing
  of the person's, or only what is on the sites already named. `cookies` is one of those: it
  reads sign-ins on those sites alone, where whoever can change a page can act as the person
  anyway. An update that adds only these asks nothing.
- Tests hold every permission the engine knows to be in the words or in that list, and the
  engine's own list of quiet ones to be the same.
- Escape, or closing the page that asked, answers an install or a removal no. It answers an
  update's question nothing: the extension stays off and its dot stays, since an Escape by habit
  shouldn't quiet something the person hasn't read. Only Keep off takes the dot away.

## One that doesn't fully work

An extension that uses an API we don't have at the top of its background stops there: its service
worker isn't registered, and nothing it does there works. Chromium tries again each time the
extension is loaded, so at every start and update, and reports each failure
(`ExtensionsBrowserClient::ReportError`, about the manifest's `background`). The engine keeps the
ids that failed until they are unloaded, and `engine.Extension.Failed` has it.

- Settings' row says "Doesn't fully work in Project B yet", and its details that part of it
  couldn't start. We know no more than that: what else of it works, and why it stopped, isn't known.
- The shell says it once, right after the person added it (`partly` in its message), as that is
  when they decide whether to rely on it: within 5 s, with the page they added it from still in
  front, and not while they type in a field of the shell's. Never of one an import brought.
- One that starts and fails at something later isn't known of. Neither is one that was
  registered and can't start another time, which Chromium only logs.

The words are ux's, 2026-12-24.

An extension that adds a panel to the developer tools (`devtools_page` in its manifest) gets no panel:
ours don't load extensions. Its details say so. One whose whole job is such a panel, as React Developer
Tools, says on its row and once as it is added that it doesn't work; those are in `panelsOnly`
(`core/extensions`), by their ids in the store, as no manifest tells them apart.

1Password starts, and leans on its app on this computer, which it reaches in Chrome by native messaging.
We don't have that, so its row and the word as it is added say that it doesn't fully work, and its
details why. Those are in `haveApps` (`core/extensions`), by their ids in the store: others have the
`nativeMessaging` permission for something beside their job. What it would take is in
docs/research/native-messaging.md. Until 2026-12-25 it was said of 1Password
only because its background failed for want of `notifications`, and went with that.

A script manager, such as Tampermonkey, does nothing until the person allows user scripts, a switch
in its details that is off at first. So the same word comes once, right after it is added, "User
scripts are off until you allow them.", and its row says so while they are off. That is for the
ones in `scriptManagers` (`core/extensions`) alone, by their ids in the store, each tried in the
real app before it is put there: others have user scripts for something beside their job, as uBlock
Origin Lite has, and nobody is led to allow them for nothing. Those have the switch and no more.

## Tests

The extension checks are part of two of the existing groups, unless `WITHOUT=extensions`.

- `tools/test.sh mock`: Go's tests with the tag (`core/app/extensions_test.go`, 8
  tests: the prompt, a package, load unpacked, pins, the popup, and the `tabs` and
  `action` APIs, on the mock engine's fake runtime), then `shell/e2e/extensions.cjs`, 42 checks: the same
  through the real UI in a browser. Its last check builds the shell without the flag and finds
  no extension UI in it.
- `shell/e2e/extension-updates.cjs`, in the mock group too: an update that asks for more, in
  every desktop shell and Settings.
- `shell/e2e/extension-marked.cjs`, beside them: one the store took down, in every desktop shell.
  `mark_checks` in `tools/drive_extensions.py` has the real engine read the mock store's answer
  (`marks.json` in its folder).
- `shell/e2e/extension-partly.cjs`, beside it: one whose background can't start, said once as it is
  added, and in Settings' row until a load where it starts.
- `core/app/extension_notifications_test.go`: `chrome.notifications` up to what the system is given,
  and a press back. `notification_checks` in `tools/drive_extensions.py` has the real engine's half;
  what macOS draws is looked at by hand.
- `tools/linux/headless.sh --extensions`: the same `tools/drive_extensions.py` on the Linux app,
  in the container. It needs a Linux app built with extensions, which none has been yet: on one
  without, it stops at the first install, as the store's page has no store API.
- `tools/test.sh app`: `tools/drive_extensions.py`, 58 checks on the real app
  (`PB_BIN`, or `build/pb/project_b`), in new profiles, and
  one with the Extensions flag turned off, where no button shows, the store's page has no store API, and the Flags
  section's switch and Relaunch turn it on. Started with the mock store as its store, on a
  port of its own so that two runs at once never share one, it installs the test extension
  and uBlock Origin Lite from the mock store's page,
  sees the content script run and an ad host blocked, pins and unpins, opens the popup and
  clicks in it, has its service worker message the tab, restarts, turns one off and removes it. The popup's opening has the worker draw
  its icon on a canvas, and the button shows it; and it takes a picture of the tab.
  Fonts Ninja, installed the same way, opens its panel on the page when its button is pressed.
  Its import part starts the app with browserdata's test home as its home and brings Chrome ·
  Personal's extensions over through Settings' Import: both install by id with no prompt. Its
  `extension_quit` part quits while a message waits for an extension whose background never started, and has to
  end cleanly and keep a cookie set just before; Settings says that one doesn't fully work, and
  stops saying it at the start where its background runs. Then, started as it ships, it opens the
  Chrome Web Store from the extension manager, installs uBlock Origin Lite with the real page's
  "Add to Chrome", and sees it block. It needs the network, and Google's page as it is today.
  Its first wait, 30 s for the store's tab, has run out once with the store answering; the
  rerun passed. Rerun once before taking that as a failure.
  `tools/drive_extensions.py fonts_ninja` runs one part. A real extension's known limit is
  written with `limit()`: reported on a `known` line until it works, and then a failure, so
  it becomes a check.
- `WITHOUT=extensions tools/test.sh app` runs `tools/check_no_extensions.py`: the library
  has no symbol of namespace `extensions`, and the main binary none of Go's extension packages.

The mock engine's fake runtime (`core/mockengine/extensions.go`) reads a package's manifest as
the real engine does and keeps the list, but runs no JavaScript: a test calls an API as an
extension would (`POST /mock/extensions/call` on the dev server) and reads back the events and
the popup the app asked for.

The existing app checks (`tools/drive_first_app.py`, 131) pass on a build with the flag and on
one without.

## Updates

An extension from the store is kept up to date with no prompt. Go says when: ten seconds after
a start, with the other background jobs ([startup.md](startup.md)), then every five hours, as
often as Chrome (`StartUpdates` in `core/extensions`). The engine does the rest
(`engine/extensions/browser/extension_updates.cc`), each extension on its own:

1. It asks the store for the version it has, at the Web Store's update address,
   `https://clients2.google.com/service/update2/crx`, or at `/update` of the store
   `--apps-gallery-url` names. The store is told the extension's id and version, Chromium's
   version, the system (`mac` or `linux`) and the processor (`arm64` or `x64`), with no cookies;
   the rest of the query is the same from every copy.
2. A newer version that this Chromium can run is downloaded, with no cookies, from the address
   in the store's answer: on `https://clients2.googleusercontent.com`, under `/crx/blobs/`, on
   2026-12-24. It is held to the id, the version and the hash the store gave.
3. `CrxInstaller` puts it in the old one's place, with no client, so nothing is granted by it.
   One the user turned off stays off. The old version's folder is deleted.

An extension from a package file is updated too if its manifest names the store as where its
updates come from. Others from files, and folders, aren't, and any other address a manifest names
in `update_url` is never asked. A check that fails is logged and made again at the next one.

**A version that asks for more is off until the user allows it**, as in Chrome. What the user
granted is kept by `//extensions`; `PreAddExtension` holds each extension added against it.
`NewPermissions` (`engine/extensions/common/new_permissions.cc`) lists what is new: permissions,
but for those Chrome gives without a warning, and sites no granted pattern covers. Chrome's own
comparison is of its warning sentences, which we don't have. Ours is stricter in one way: a
permission that isn't on the short list of quiet ones asks, `proxy` among them.

How the user sees it (ux, 2026-12-23): nothing pops up. A dot on the Extensions button, whose
name becomes "Extensions, 1 is waiting for you", and a row in its menu, "Asks for more
permissions"; in Settings the row says "Off: its update asks for more permissions". Each opens
the question, with only what is new. Allow turns it on. Keep off takes the dot away until a
version asks for something else, and leaves the rows. Escape answers nothing.

## What the store took down

The store's answer to an update check also says when it took the extension down, or warns of it:
`_malware`, `_policy_violation` or `_potentially_uws`, set to `true` on its `updatecheck`. So an
extension from the store is known as harmful at the next check, soon after a start or within
hours, and nothing more is sent to anyone for it. `ExtensionUpdates::OnMarkRead` turns it off,
keeps its data, and keeps the mark in the extension's prefs. The reason is Chromium's
`DISABLE_GREYLIST`, whichever mark it is.

What the person sees (ux, 2026-12-24; `core/extensions/marked.go`):

- **Harmful:** the question opens by itself, once, at the first good moment: the person goes to
  another tab, opens a page, or comes back to the window, with no other question about an extension
  up and nobody typing in the shell. With none in ten minutes it opens all the same. The extension
  is off by then, so nothing is lost by waiting. Answered or closed with Escape, it doesn't open by
  itself again. The Extensions button has its dot from the start until it is answered.
- **The milder two:** the dot alone.
- Its row in the menu, and in Settings, says why it is off. Both open the question.
- **Keep off** makes it the person's own choice: the dot goes, and it stays off if the store takes
  the mark back. **Remove** asks what removing asks elsewhere. **Turn on anyway** is the quietest
  answer, and for a harmful one it is only in the question its switch in Settings opens.
- Turned on anyway, the same mark doesn't turn it off again, and Settings' row keeps saying it. A
  worse mark is news.
- A mark taken back turns on one nobody answered about. One the person had off already gets the
  line alone.
- No other extension can turn a marked one on (`ManagementDelegate::EnableExtension`).

**Where this differs from Chromium:** it never lets one marked as malware run again while it is
marked. Here the person can, since it is their browser, but never by a slip. The other two marks it treats as we do.

## The store's signature

A Web Store package has two signatures: its developer's, whose key gives the id, and the
store's own. Every package from the store must have both, since 2026-12-23: extensions update
with nobody looking. Chromium's verifier checks them over the whole file and has the store's
key built in (`CRX3_WITH_PUBLISHER_PROOF`; `engine/extensions/browser/store_package.cc`).

| How it comes | Held to |
|---|---|
| The store's page, Import by id, an update | Both signatures, and the id asked for |
| A package file the user picks | Its own signature. Its updates come from the store, if its manifest names the store's address, and need both |
| An unpacked folder | Nothing: it has no signature |

A first install that fails says "It couldn't be verified as coming from the store.", over the
page for the store's page, under the title Couldn't add "Name" (`refused` in the shell's
message; ux, 2026-12-23). A file that isn't a whole package says "The file from the store is
damaged.", and any other failure is Chromium's own sentence. An update that
fails leaves the version installed as it is. Both write Chromium's reason in the log.

`--pb-unsigned-store` skips the store's signature and nothing else, for tests: our test
extension can't have one. The published Mac app, an official build, ignores it. The published
Linux app is the build the tests run, so there it works, with a warning in the log. As in Chrome, `--apps-gallery-url` also lets a page's install carry the
store's test key.

## Checks to discuss

What is open, each to be discussed and then built or dropped. Went through on 2026-12-24.

- **No list of malicious extensions on the device.** Chromium's comes with Safe Browsing: a list
  from Google, and a request to Google with the extension's id on a match, both with an API key.
  It goes with that decision for pages, as do checks on what extensions load. Until then an
  extension from the store is held to [the store's word](#what-the-store-took-down), and one from
  a file to nothing.
- **A person can't narrow an extension's sites** ("on click", "on specific sites"), or take back one
  permission it asked for while it ran, but by removing it (ux, 2026-12-24).
- **Requests extensions make, and redirects they cause, are not put to our URL policy**, because
  the policy covers top-level navigations only. See "URL policy on every request" in
  [todo.md](todo.md): `declarativeNetRequest` and `webRequest` sit in the same hook that a
  proxy would.

Left as they are:

- An installed extension's files are not checked again, against `verified_contents.json` or by the
  install verifier, which is never started. Whoever can change them in the profile can change
  the app too. Installs and updates are held to [the store's signature](#the-stores-signature).
- No management policy: nothing can forbid an extension, a permission or a host. For a company's
  settings, which there are none of.
- Any CRX3 from a file installs, held to its own signature. Its question says it isn't from the
  store.
- Any origin `--apps-gallery-url` names is a store, over plain http too: whoever starts the app
  chooses it.
- The supervised-user question (a child needing a parent's yes) is always answered no.

## Open for the owner

- **Extension commands have no keys.** `commands.getAll` lists them without shortcuts, and
  nothing fires `commands.onCommand`. They belong in the keymap, with the menus work.
- **`action.openPopup`, `tabs.move`, zoom, groups** and the other functions not in the table above answer "not available".
- **Extension pages in tabs** (an options page, `chrome-extension://…` typed in the bar) load,
  but the URL gate treats them as any page.
- **Which of the most used extensions work** was tried on 2026-12-25, thirteen of them from the
  store in the real app, and the same in Chrome for Testing. None ended the app.
  - Do their work: uBlock Origin Lite, AdBlock, Adblock Plus, Vimium, Google Translate, SponsorBlock,
    Dark Reader, and Tampermonkey once Allow user scripts is on.
  - Grammarly shows itself where you type; its corrections weren't tried.
  - React Developer Tools finds React in a page, but its panel has nowhere to show, as there is no
    developer tools window; the app says so.
  - 1Password's background starts, now that there is `notifications`. It looks for its desktop app by
    `nativeMessaging`, which is refused, and the app says that it doesn't fully work. Its button
    opens its page to sign in; what follows, and its filling, needs an account, so it isn't judged.
  - Bitwarden signs in, shows its vault and fills a sign-in form from its popup, as in Chrome: tried
    with a made-up server on the same computer and made-up logins, 2026-12-26. It needs the local
    server fix (docs/local-network.md). Its own list at a page's field isn't judged. Added
    before that fix, it reaches such a server from the first start with it; nothing has to be added again.
  - LastPass's filling needs an account, so it isn't judged.
- **What the first launch after a link costs.** Twice, the first start of a freshly linked
  extensions build printed nothing for a minute, and the next start was normal. Not looked into.
- **The store** is decided: it is a website, the Chrome Web Store by default, and the mock
  store when the two switches name it. Left open by how Chromium's installer works: there is
  one download address for all installs, so the two stores can't both install in one run.
