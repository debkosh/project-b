# Web apps: installing a site

A design, 2026-12-15, agreed the same day. Written so far: the list of installed apps, reading
what a page offers, the menu item and its question, the app's window, `--app=<id>`, the
browser's windows kept while only an app is open, Settings, Apps, the Mac's icon, and badges on
its Dock icon. Its Go tests pass, and `tools/check_web_apps.py` passed on the real Mac app on
2026-12-15, and `tools/vm/check.py webapps` with the packaged app in the VM the same day: the
question, the icon in Applications, the Dock's count, and Settings, Apps. Push on a Mac is written, and
`tools/check_push.py` passed on the real app that day. Push on Android is written, and
`tools/drive_android.py pushes` passed on Android 10, 14 and 17 emulators by 2026-12-17. Installing on
Android is written, and `tools/drive_android.py home_screen_sites` passed on Android 10, 16 and
17 emulators on 2026-12-17. Linux's icon, counts and push are written, and
`tools/linux/check_web_apps.py` passed with the Flatpak on KDE (Arch Linux ARM) and GNOME (Debian
13), both on Wayland, the same day. The owner asked for PWA support ("we need pwa support"), with few browser
features in an app's window and all of what makes an app useful: alerts, push and badges.

## The scope

**In:**

- **Installing:** a site that offers itself as an app gets its icon where the system keeps
  apps, opens in a window with no tabs and no address, and is listed in Settings. On Android
  it gets an icon on the Home screen.
- **Alerts:** a site's notifications, on Android too, where none show today.
- **Push:** a site reaches the person with its page closed.
- **Badges:** a site's unread count on an icon.

**Out:**

| Left out | Why |
|---|---|
| Zoom, Share, Find, Print and the like in an app's window | The owner: not needed. Where the Mac's menu bar and keys already do them, they stay |
| An app's own running Dock icon on the Mac | The window would have to be drawn by a second process |
| An app's own card in Android's recent apps | Android keeps one window ([large-screens.md](large-screens.md)) |
| Opening files or links of the system with an app, shortcuts in its icon's menu, `navigator.install()`, installed apps in sync | Not asked for |

## Decided

- 2026-12-15, the owner, on what basic means: "No we would need nessesities like alerts and
  push and badges i meant the browser shell features like zoom share etc".
- 2026-12-15, the owner: the first phone version has no Find or Share inside an app ("Yes").
  Android's Back and pulling down to reload must both work there.
- 2026-12-15, ux: the install item is in the menu only, with no icon in the address field; the
  app window has a bar, 44px or as tall as centres the Mac's own buttons in it, with Back, Reload, the app's name and a ⋯ menu.

- 2026-12-15, the owner, "Yes", asked two things: that push goes through Google's service, and
  that building starts on this plan. The plan he was told: an app shares the logins of the
  profile and workspace it was installed from, and on the Mac its open window sits under
  Project B's Dock icon.
- 2026-12-15: opening Project B from the Dock or Finder while it runs opens the browser's window
  when only apps are open. With one there, macOS brings back the window used last, which may be
  an app's, as they share the icon.

## What the person sees

- **Install Recipes…** in the ☰ menu and in File, shown only on an https page whose manifest
  has a name, a start page, an icon and a display of its own (`standalone`, `minimal-ui` or
  `fullscreen`). For a site already installed it is **Open Recipes**. On a phone it is **Add
  to Home screen…**, in the menu sheet.
- **The question** has the icon, the name, which can be changed, and one quiet line: the site,
  and the workspace when there is more than one. Its title is "Install Recipes?", on a phone "Add
  Recipes to Home screen?". An icon that doesn't load is the name's first
  letter on the site's colour, and never an error. The page installed from becomes the app's
  window as it is, with no reload, and leaves the browser; a window it was alone in gets a new
  tab. On Linux the desktop then asks as well, and one that can't add the icon has us say
  "Couldn’t install Recipes: This desktop wouldn’t add it to your apps. You can keep using it in this tab."
- **The app's window** has our bar and the page. Its ⋯ menu: Open in a tab,
  Site settings, Remove. The shells' Downloads button joins the bar once a download has begun in
  that window. On a phone there is no bar.
- **On another site**, as when signing in, the bar shows that site's host under the app's name,
  as the address field would show it, with "Not secure" before it on http. A phone shows a bar
  only then, with a close that goes back to the app. The page's own title is never shown there,
  as a site could name itself anything.
- **A link that opens a new tab** opens in a browser window, in the app's workspace.
- **Settings, Apps:** every installed app, with its site and its workspace.
- **Removing** asks first, with one line, "You stay signed in to recipes.example." It takes away the icon and the entry, and leaves the site's data, which Sites clears.

## How it is built

**Go owns it.** `core/webapps` keeps the list in the profile, `webapps.json`: an id Go makes,
the manifest's id, name, start page, scope and workspace, and the icon beside it. It decides
what can be installed, which window an app has, and whether an address is the app's own.

**The engine adds one event,** `PB_EVENT_MANIFEST`: the manifest of the page a tab shows, told as
content reads it, and an empty one once the tab shows a page with none. Content's
`PageManifestManager` fetches, parses and keeps it, also for a page gone back to. The icon comes
by `save_image`, which fetches an image as the page would and writes a PNG. `GetDisplayMode`, a
hook Go already gets, will tell the page it runs as an app. Chrome's own install code
(`chrome/browser/web_applications`) depends on Chrome's browser layer, which we don't link, so it
is a reference only.

**An app's window is an ordinary window with one tab** and a page of its own in place of the
shell, the same whichever shell the profile uses (`shell/src/apps/shell/app`). `create_window`
names the page a window holds already. It takes no other tab: `core/tabs/appwindow.go` sends
whatever would open one there to a browser window, opening one if there is none.

**Installing:** the menu item asks the window's shell to show the question (`installApp`), and
the icon is fetched meanwhile, which Install waits for. One that can't be had is drawn by the
shell (`shell/src/ui/letterIcon.js`) and comes with the answer. Then the tab itself moves into
the app's window (`tabs.MoveToApp`).

**The page knows it runs as an app:** content asks for a page's display mode each time it sizes
it, and Go answers `standalone` for a tab in an app's window (`core/cmd/lib/main.go`), so a site
that hides its own "Get the app" line there does. A tab moved into the app's window hears it with
no reload (checked in the real app).

**On Linux the desktop has the last word.** The portal asks the person too, and only its yes
installs: after a no nothing is kept, and when the desktop can't add the icon, the window that
asked says so. A rename goes the same way.

**The desktop file's name** is the Flatpak's id, `.app_` and the app's id. The portal from 1.19 on
takes it only if each part starts with a letter or an underscore, with a dash only in the last.
Under the Flatpak's first id, `io.github.sudiptadeb.project-b`, KDE answered "Desktop file id is not
valid" to every site, so the Flatpak is now `io.github.sudiptadeb.project_b` (docs/research/linux.md).
The launcher's tests hold its names to that rule.

**Ubuntu 24.04 refuses every icon,** any Flatpak's: its portal checks each in a sandbox that its
AppArmor rules don't let start, and answers "Dynamic launcher icon failed validation" (found in a
VM, 2026-12-17: the checker takes the same icon without `--sandbox`, and with it says "bwrap:
loopback: Failed RTM_NEWADDR"). It is Ubuntu's bug 2069526, open since June 2024. Ubuntu put the rule that
mends it into 24.04 and took it out again that year, as it broke other Flatpaks; its package list
has it in 26.04, where we haven't tried.
Nothing here checks for that release, so the day it is mended, installing works. The other way,
writing the desktop files ourselves, needs the Flatpak to have write access to the person's
applications folder, through which an app can leave its sandbox.

**Opening one** is a start of Project B with `--profile` and `--app=<id>`. When the profile is
running, the hand-over that carries addresses today (`core/instance`) carries the app's id too,
and the running copy opens the window or brings it to the front.

| | The icon | To check first |
|---|---|---|
| Mac | Written (`oskit/launcher`): a small app in `~/Applications`, made and signed on the Mac as it is installed, whose script starts Project B with the profile and the app's id. Renaming makes it again; removing takes it away. A probe made this way opened with no warning on macOS 26 | Its script, run as macOS runs it, opens the app with Project B running. Still to check: opened from Applications itself, with Project B running and not, and after an update |
| Linux | The desktop's launcher portal (`DynamicLauncher`, `oskit/launcher`), which asks the person itself and writes a desktop file that starts the Flatpak with the app's id. Each app's window has that file's name for its app id, so the desktop shows it under the app's icon. A rename asks again, as the portal changes no file without. Chrome does the same inside a Flatpak, behind a flag in 160 | Checked on GNOME and KDE: the question, the icon, the window, and a start from closed. KDE's question has the name without the site's address, which GNOME's shows. Still to check: Ubuntu 26.04, and after an update |
| Android | A pinned shortcut (`ShortcutManager.requestPinShortcut`, `oskit/launcher`), which Android asks about itself. No app can take one away: a removed app's icon stays, greyed, until the person drags it off | Back works with our bars gone (checked on Android 10, 16 and 17). Still to check: pull to reload there |

### On Android, in the one window

Android keeps one window and the engine's code there is written for one, so an app
is a page of that window shown with none of our bars, not a window of its own. Reviewed by ux,
2026-12-17:

- **Its icon** opens it, or shows its page as it was left. **Project B's own icon,** or a link from
  another app, shows the browser at the tab used last; the app's page stays open behind it.
- **The switcher** doesn't show an app's page, and the tab count doesn't count it.
- **Back** goes back in the app's page, and with nothing to go back to leaves to the Home screen.
- **A link that opens a new tab** opens an ordinary tab in the browser. Back there, with nothing to
  go back to, shows the app again, and the tab stays.
- **On another site** a slim bar has that site's host, cut at its start, "Not secure" on http, and a
  close that goes back to the app.
- **No bar on a wide window** either, whichever shell it has.
- **Remove and Site settings** are in Settings, Apps alone, as the app has no menu.
- **The status and navigation bars** take the site's theme colour, or the theme's own without one,
  with dark or light icons, whichever show on it.
- **The icon** is the site's picture, which the Home screen draws small in a white circle, as it
  does any that isn't made to be cut to a shape. Not done: a site's `maskable` icon, when its
  manifest has one, filling the circle. The engine would tell Go which icons are, and the
  shortcut take that one as an adaptive icon.
- **Removing** greys the icon, which stays until the person takes it off: Android lets no app do
  that.

Chrome's installed sites have no menu and the same slim bar; Firefox's keep a toolbar. One thing
is less than Chrome's: it gives each installed site its own card in the recent apps, where ours
all share Project B's.

**Start-up.** Opening Recipes while Project B is closed opens only Recipes. The session holds
browser windows only, and is left as it is while none is open, so they come back when a browser
window is next wanted: Project B opened, a link, New Tab. Closing the last browser window while
an app is open is as a quit is, and keeps them too (`core/app/appwindow.go`).

## Alerts, push and badges

They work for any site the person allows, installed or not, as the permission is the site's.

**Alerts on Android** show, and a click on one reaches its site, also once Project B has been
swiped away. `clients.openWindow()`, which a service worker's click handler opens its page with,
is answered on every platform.

**Workspaces.** Content looks for the worker of a clicked notification in the profile's own
storage alone (`GetStoragePartitionForUrl`), so the engine names the workspace's storage for that
call, as it does for a push, below.

**Push** needs a service that holds a connection for the app and gives each site an address to
send to. **Google's**, as Chrome uses, decided 2026-12-15:

| | Google's | A server of ours |
|---|---|---|
| Sites | Already send to it | Some take only the push hosts they know |
| A phone, the app closed | Google's Play Services wakes the app; a phone without them gets no push | A connection of our own kept open, or a second app (UnifiedPush) |
| To build | Chromium's client, `components/gcm_driver`, and a push service over it. Chrome's own is 1,900 lines and in its browser layer, so ours is written, with Chrome's as the reference | The same service, a client, and a server to run, perhaps Mozilla's autopush |
| What it learns | That this copy gets a message from a site, and when. The message itself is encrypted to the browser | The same, but it is ours |

- **Nothing connects to Google** until a site the person has allowed to notify asks for push.
- **On a Mac and Linux** a push arrives while Project B runs, and otherwise at its next start.
- **A push reaches its own workspace.** Content delivers a push, and a notification's click, by the
  site alone, and asks the engine which storage the site is in. It asks inside the call that
  delivers, so the engine names the workspace's storage for that call (`StorageScope`), with no
  change to Chromium. A subscription is kept with its workspace, as service workers' numbers are
  each storage's own and the same one can be in two.
- **Ending a subscription finds its workspace too.** Content gives only the site and the number,
  and leaves emptying the service worker's own record to us.
  With one subscription of that site and number it is that one. With more, for the same site in
  two workspaces:
  - *A page or worker unsubscribes:* it is a workspace with a running process that may use the
    site's data, which is what content itself asks of the caller
    (`CanAccessDataForOrigin`). With the site open in both, both end: one kept by mistake would
    go on sending to a person who turned it off, and one ended by mistake comes back when the
    site next subscribes, as many do when opened.
  - *A service worker is removed, or a workspace's are all wiped:* it is the ones whose service
    worker no longer has the subscription's token (`GetSWData`, under a `StorageScope`).
- **Google's service takes a browser that isn't Chrome** (tried 2026-12-15 by a script that does
  what `components/gcm_driver` does, with no API key). It checked in, registered subscriptions
  for a site's key and held the connection, and each push, sent as a site's server sends one,
  arrived with its bytes as sent: 7 of 7, two of them under a name of our own over port 443. The
  first push after signing in took up to 9 s, later ones about 0.1 s. Two things Chromium's
  client already does matter: each subscription has a new id of its own, as Google answers 410,
  "unsubscribed or expired", for one another client has used; and a registration is tried again,
  as the first after checking in is refused (`PHONE_REGISTRATION_ERROR`) for a few seconds.
- **On a Mac it works** (`engine/browser/push.{h,cc}`, 2026-12-15): `tools/check_push.py` sends
  real pushes to a site in two workspaces. Each reaches its own service worker alone, with no page
  open, and one sent while the app is shut comes after its next start. Go asks for the connection
  once a start is over (`CheckPushes`, docs/startup.md), and it is made only if a site is
  subscribed. A site that may no longer notify is unsubscribed then too, and at once when its
  setting changes, so a blocked site keeps no connection open. Linux has the same
  code, and the same check passes in the installed Flatpak on KDE and GNOME (2026-12-17).
- **What is kept** is in the profile's `chromium` folder: the subscriptions in `push.json`, and
  Chromium's client's own files in `Push/`. The client seals its sign-in to Google; ours gives it a
  fixed key, so that is no protection beyond the folder's own. The keys that open the messages are
  beside it unsealed, as Chromium has them, and so are the cookies. The Mac's keychain would
  protect only that sign-in, and a refusal there would lose every subscription.
- **A push that shows nothing.** A site promises that each one shows a notification. Once a
  push's worker has ended, the engine counts the push if the site showed nothing meanwhile and no
  page of its is in front. The third in a row shows one of ours, that the site is working in the
  background, whose click opens its page in Settings, Sites. Anything shown starts the count
  again. Chrome shows its own sooner, after a budget kept in its browser layer. Content's count of
  a worker's visible notifications is no help: it keeps one the person swiped away for days.
- **On Android** Google Play services registers a site and brings its pushes, also to a closed
  app: `PushReceiver` starts Go and content with no window, the push goes to its worker, and the
  app ends again. Opened meanwhile, it shows its window as any start does. Swiped away while a
  push is handled, the app loses that push: Android ends the worker's process at once (found
  2026-12-16, on Android 14). A phone without Play
  services gets no push. `tools/drive_android.py pushes` sends real ones; it runs only when named.
  It has no check yet of the hosts the app reaches, as the Mac's run has (`tools/net_hosts.py`).

**Badges.** Content hands a page's or a service worker's count to the engine's `BadgeService`
(`engine/browser/badges.cc`), which tells Go the workspace, the address and the count
(`PB_EVENT_BADGE`). Go gives it to the installed apps that address is of; a site that isn't
installed shows none. Counts last while Project B runs. macOS shows a packaged app's count only
once the person has allowed its notifications, asked with badges among them, so the first count
asks, as the first notification does (`oskit/notify`). Someone who allowed them before isn't
asked again: tried with a small app in the VM, 2026-12-15. The bare binary asks nothing and shows
it always, so `tools/check_web_apps.py` can't see this; `tools/vm/check.py webapps` does. Someone
who refused Project B's notifications sees no count until they allow them in System Settings.

| | The count shows |
|---|---|
| Mac | On Project B's Dock icon, the sum of the installed apps' counts, as they have no icon of their own running: "99+" past 99, and a dot when a site gives no number |
| Android | The launcher's own dot or number, from the site's notifications |
| Linux | On each app's own icon (`com.canonical.Unity.LauncherEntry`), where the desktop's dock listens. KDE's taskbar shows it (seen 2026-12-17), and Ubuntu's dock is said to; GNOME alone shows none, though the signal goes out there too. A site that gives no number shows none |

## Tests

- **Go:** which manifests can be installed, what is in an app's scope, the list kept across a
  restart, and the session keeping the browser's windows while only an app was open.
- **The mock:** `shell/e2e/web-apps.cjs`: the question in each desktop shell, with the site's icon
  and a drawn one, the app's window, another site and not secure, and Settings, Apps, with an
  entry for each new screen in the catalogue. Passed 2026-12-15.
- **The Mac's icon:** `oskit/launcher`'s tests make, rename and remove real ones in a folder of
  their own, and check macOS reads and verifies them.
- **Alerts, push and badges:** the web-features registry's rows for notifications, push, badge
  and badge-sw change with their probes, and a push is sent to a test site with its page closed.
- **The real app on the Mac:** `tools/check_web_apps.py`, in `tools/test.sh app`: a test site with
  a manifest and a service worker is installed, goes to another site and back, counts on the
  Dock, is opened again by its icon's script, opens alone and offline, and is removed. It puts one
  app in `~/Applications` and takes it away. Passed 2026-12-15, 31 checks. The icon opened from
  Applications, how it looks and the Dock are for a desktop.

- **On a Linux desktop:** `tools/linux/check_web_apps.py`, run by name with a deskrig VM up and a
  Flatpak bundle: it answers the desktop's question through the accessibility tree, reads the file
  and the count's signal, starts the app from its icon with Project B closed, turns a rename down,
  removes it, and then runs `tools/check_push.py` in the installed app. Its pictures are to be
  looked at: whether the window is under its own icon shows only there.
- **Pushes:** `tools/check_push.py`, in `tools/test.sh app`, as above, with `tools/webpush` as the
  site's server. It may reach Google's two push hosts, and any other part that does fails
  (docs/testing.md). `tools/vm/check.py push` has the packaged app show a push's notification, and
  a real click on it opens the page its service worker asks for, in the site's workspace, for
  Main and for another. On Android `tools/drive_android.py pushes`, by name alone.

## Order

1. A trial of Google's push, as everything in push stands on its answer: done, above.
2. Alerts on Android: small, and useful at once.
3. Installing, the shared part and the Mac, with the badge.
4. Push, on the Mac and Android.
5. Installing on Android, then Linux with its push and badge.

Each is released to Dev as soon as it passes.
