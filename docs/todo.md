# To do

What is decided but not built, and what is waiting for a discussion. Last updated 2026-11-18.
Take an item off when it lands or is dropped.

## For discussion with the owner first

- **New tabs made only so a window doesn't close** ([windows.md](windows.md#every-window-has-a-tab-decided-2026-11-18)),
  to go through one by one (the owner, 2026-11-18: "we need to discuss which are the ways
  where we create new tabs just so that the window does not close"). Built on branch
  newtab-always:
  - *A workspace delete* gives a window that held only that workspace's tabs a new tab in
    the first workspace, before they close, rather than closing it (and perhaps quitting).
  - *The welcome, finished,* leaves a new tab where its own tab was, when it was the
    window's only tab.
  - *A restored window with no tabs* (a session saved by an older version) gets a new tab.
  Everywhere else the last tab going closes the window: Close Tab, a tab's close, the
  phone's back key, a move to another window, an extension's tabs.remove, and closing a
  settings tab that was the window's last.
- **The UX comparison's items 11 to 20** ([ux-comparison.md](ux-comparison.md#what-to-do-ranked)),
  to talk through with the owner one at a time (2026-11-16: "rest goes to todo and lets
  discuss those here one at a time"). The three faults and items 1 to 10 are being built.
  - *11, phone gestures:* pull down to reload, and a swipe up on the bar for the switcher. M.
  - *12, settings for a daily browser:* built 2026-11-18 in two layouts, sections alone from
    2026-11-20 ([settings.md](settings.md)): search, the status line with the default
    browser, Clear browsing data, Block ads on every site, Ask where to save, Import and Run
    setup again; then Clear browsing data from a time, Sites with each site's data, Clear
    cookies when the app quits and Save to, a desktop's (the owner, 2026-11-18: "in phones
    no save to... less code to maintain").
  - *13, a first-run walkthrough:* built, on the Mac in 0.2.78 to 0.2.82 and after, and on
    Linux ([onboarding.md](onboarding.md#built)): the welcome brings bookmarks, history and
    passwords over from another browser on the first start.
  - *14, saved passwords and autofill* (daily-use row 12). L.
  - *15, printing* (daily-use row 13). L.
  - *16, the ☰ menu:* a zoom row and New window at its top level. S.
  - *17, Mobile error pages:* the main button at the foot, in the thumb's reach. S.
  - *18, the site panel:* cookies and site data with Clear, and the certificate's details. S.
  - *19, HTTPS first:* try https before http, and warn before an http-only site. M.
  - *20, Mobile:* settings and downloads outside the tab count (our pages are tabs, decided
    2026-11-14). S.
- **A start that gives the UI thread back.** On a cold start the shell's request for its page
  waits about 90 ms on the browser's UI thread: first for Go's synchronous start (the window,
  about 35 to 40 ms, its show, the menus and managers, until about 140 ms), then for macOS's
  launch step, about 50 ms with no Chromium task. Serving the request takes under 1 ms. Making
  the shell first and starting its load before the window (branch `shell-first` on origin)
  moved the load from about 52 to 11 ms but the first paint not at all, interleaved 2x5 on
  2026-11-15 (warm 247 main, 253 branch; fresh 259, 243). Serving chrome://shell's files off
  the UI thread gains nothing: they are read on the ThreadPool already. What could gain is
  making Go's start asynchronous, so the request is served while Go builds its managers and
  window: a change to how Go and the engine start, with at most those 90 ms to win.
- **Dragging tabs** between workspaces (Spaces), and pinned tabs into folders: next, in
  `split-view.md`. The Mobile shell's switcher drags a card onto another within one workspace only.
- **URL policy on every request.** Each request is allowed or blocked by policy. The options so
  far: a proxy in the browser process, or rules in content's network layer, before each
  request is sent. Not discussed yet; nothing to build until it is.
- **Menus and shortcuts, what is left.** Built for macOS ([menus-shortcuts.md](menus-shortcuts.md)).
  Not discussed yet: the six points from the guidelines at its end. Decided, not built:
  catching keys at the window (the late keys after clicking a suggestion), the menu editor,
  the in-app menu for Windows and Linux. Ctrl+Cmd+F works through the driver; the VM test
  should confirm it with AppKit's own dispatch.
- **Certificate revocation.** Recommendation: Go fetches Google's CRLSet, with a copy in the
  bundle. `revocation.md` in the same folder.
- **Browser contexts for automation** (what Playwright needs). `browser-contexts.md` in the same
  folder.
- **A new tab page and a crash page.** A crashed page shows the frame colour today.
- **Content's own `chrome://` pages** (such as `chrome://gpu`) pass the gate but don't load,
  because the resource pack lacks their files.
- **What the first timelines show** ([logging.md](logging.md), baselines in `tools/baseline/`, medians of 10
  starts of the development build, 2026-11-12). Nothing is changed yet; each is for a decision.
  - *Settings is laid over the window before it has drawn anything.* From the click: over the window at 3 ms
    on the Mac and 7 ms on the Android emulator; its first paint at 71 ms and 117 ms; its first frame on screen
    at 132 ms and 163 ms. On Android the window's first frame with the empty overlay is on screen at 45 ms, so
    the phone shows a blank page for about 120 ms: the flash. The Mac covers the window for as long.
  - *A first frame takes long to reach the screen after it is painted:* 64 ms on the Mac for the shell at
    start-up and 62 ms for settings, about four frames; 118 ms and 45 ms on the emulator.
  - *Mac start-up is 296 ms to the shell on screen.* The larger steps: 27 ms before `main`, 41 ms to content
    ready, 39 ms to the window, 53 ms from the window shown to the first tab's commit, and the 64 ms above.
  - *Input on this Mac is not late:* a real click reaches the window 1 to 2 ms after the OS made it and the
    shell 1 ms later. One real Cmd+T took 22 ms from the window to Go, against 0.5 ms through the driver;
    one sample, worth a look. The macOS VM's lag (clicks landing 1 to 3 s late) hasn't been read this way
    yet: `tools/timeline.py` on the VM's `timeline.log` will say which side it is on.
  - *Android start-up is 989 ms on the emulator:* 276 ms from Go started to the shell's commit, and 202 ms
    from the shell's first state to its first paint.
  - *Go sends to the shell before its script listens:* each start logs "__shellReceive is not defined" a few
    times on stderr. The snapshot that follows `ready` makes up for it.
- **Slowness, fixed at the cause, never masked:** a stale picture after a resize, and a brief
  flash at launch. The rejected masking attempts are on branch `parked-window`.
- **Android:** the colour before Go starts. See [android.md](android.md#the-shell-on-a-phone).
- **Extensions: the checks left out, and what is open.** Releases carry extensions since 0.2.25,
  on by default since 2026-12-23; they install from the Chrome Web Store. Every
  check skipped on purpose (hashes, publisher proof, blocklist, policy, content verification,
  host scrubbing) and every open behaviour is listed in
  [extensions.md](extensions.md#checks-to-discuss), to decide,
  along with the URL policy above covering what extensions request.
- **Checking store packages against Google's signature.** Today a Web Store package is held to
  the plain CRX3 check only, not to Google's publisher proof. No checks for now, by the owner's
  call; to discuss later.
- **The window's drag region.** Whether it can be simplified. The current fix is in 0.2.23.

## Decided, not started

- Move focus decisions into Go (fixes Cmd+W pressed twice quickly).
- An engine stress test against other engines, once the owner calls the engine solid.
- **Extensions, later** ([extensions.md](extensions.md#open-for-the-owner)): keys for extension commands, with the
  keymap; and trying Bitwarden, Okta, 1Password (needs `nativeMessaging`) and Grammarly
  (needs `identity`) past their install.
- A comparison of JS frameworks for the shell, and the final language decision.
- **The mock as a small desktop.** A desktop with one Project B icon that launches the app;
  the mock OS moves the window from the drag regions Go reports, resizes it from its edges
  and corners (each size a WindowChanged, so live resize is testable without a VM), and
  its close, minimise, zoom and full screen buttons send the window requests the real
  window does.
- **The mock as close to the real engine as it can be.** The mock stands in only for
  Chromium and the native window; the Go app and the pages run unchanged. Known gaps: keys
  come from the mock page's buttons, not through the window's browser-or-page-first
  routing; focus requests are ignored; the mock page is buttons, not a site, and runs no
  extension pages. Contract tests, the same scenarios run against the mock and the real
  engine, are how a gap gets found and closed.

## The standard shell

- See the command box over a page in the real app (0.2.69 on): the page through the 80%
  scrim, light and dark. Seen on the mock only.
- For the owner: a pinned tab is marked only by its place, first with a rule after the pins.
  A pin glyph on the row is the next step if that's not enough; recommended to wait for his
  use of it.

## Shells, the contract and the shell menu

- **The shell menu in the other shells.** Standard's ☰ and Mobile's ⋯ draw Go's menu
  ([menus-shortcuts.md](menus-shortcuts.md#the-shells-menu)); Fox, Minimal, Terminal and Curve
  still have a Settings button or a menu of their own. Next: move Standard's `AppMenu.vue` to
  `shell/src/ui` for Fox and Terminal; a Svelte one for Minimal and Curve. Ask the owner whether
  each shell should have it (recommended: yes, it is the "everything you can do" menu).
- **A submenu's own submenu** shows as its items between lines in the shared menu (View's
  Shell). Make `ui/ContextMenu.vue` open a third level only if the owner asks.
- **Pinned tabs, later steps** ([windows.md](windows.md#pinned-tabs)): reordering pins, a pin
  that follows its tab, extensions seeing `pinned`, and a contract rule (40 to 49 are free for
  it), once more shells draw pins.
- **Rules not yet met:** rule 19 (our tab's title) and rule 31's Site settings control by
  Curve and mobile-native; the lists in `shell/e2e/shell-contract.cjs` name who
  brings each.
- **Minimal's Svelte parts are ports** of the shared Vue ones (`PageDialog`, `PageMenu`,
  `Downloads`, `FindBar`): a change to one is made to the other, or both become shared Svelte
  parts once a second Svelte shell wants them.
- **The memory bench's GPU figure swings.** `tools/bench/memory.py` reads macOS's footprint,
  which counts the GPU process's purgeable graphics memory (about 640 MB) only when it isn't
  volatile at the sample: the same build read 821 MB and then 38 MB. Read the footprint by
  category without the reclaimable graphics memory, or take several samples, before trusting
  a GPU number.

## Small fixes

- **An extension's load over a new tab someone types in.** `chrome.tabs.update` with an address
  loads in the active new tab, and Standard's box goes with the new tab: what was typed is lost,
  and what is typed next reaches nobody, as the page doesn't take the keyboard then
  ([windows.md](windows.md#focus-is-gos-decided-2026-12-04)). Old and rare (found 2026-12-25).
- **On a Mac, the first press on a window behind another app's only brings it forward.** TextEdit's
  own question takes that press (macOS VM, 2026-12-25); ours, and all a shell draws, needs a second.
  Chromium asks the embedder: `acceptsMouseEventsOption` of the view's delegate. UX decided on
  2026-12-25: all the shell draws takes that press, as Chrome's own tabs and toolbar do, and web
  pages stay as they are. With a question showing in the window, a page's own dialog included, the
  first press anywhere in it only brings it forward. A question in a tab that isn't shown or in
  another window doesn't count; in split view, one in either half does. A menu, a download's bar,
  the update card and a certificate or dangerous-site page are no questions.

- **Native Mobile: keys go to the page while a sheet is open.** On a phone with a keyboard,
  letters typed as a question opens reach the page behind it, and nobody has tried whether Tab
  stays inside a native sheet. Web Mobile's sheets keep both (mwshell.cjs,
  `drive_android.py typing_as_a_site_asks`).

- **Relaunch after an update forgets `--user-data-dir`** (seen in the published Dev, 2026-12-24). A
  copy started with that switch comes back on the default profile, not on its own. A test copy that
  relaunches so would open the person's own profile.
- Mobile (native)'s Tabs page has no Search tabs, which the web Mobile shell's has: a search
  button, and with four or more tabs a field, filtering the cards by title or address
  (ux, 2026-12-08). A Notes line.
- The phone's Tabs page could have a menu of its own in ⋯'s place, with Close all tabs and the
  like, as Chrome's tab switcher has; its bar shows only the count and ⋯ now (ux, 2026-12-08,
  [ux-guide.md](ux-guide.md), The phone). Both Mobile shells. A Notes line.

- Mobile (native)'s certificate sheet (`Certificate.kt`, [cert-error-page.md](cert-error-page.md#the-certificate)):
  a serial number's row keeps Copy's 48dp as its height, about 15dp more under it than under
  the other fields. Let Copy reach past its row unseen, as the web Mobile sheet's does, the
  next time the native sheets are touched for another reason (ux, 2026-12-07: not worth a
  build alone). Spacing: no Notes line.
- On Android, a tap on the address field selects the whole address, and WebView raises its
  Cut/Copy/Select all menu with it, over the page's row. ux, 2026-11-20: keep the address
  selected but hold the menu back, as Chrome does, showing it only on a long press or a drag
  of the handles; the page's row has Copy. Needs a custom action mode callback on the
  WebView in the Android app, and an emulator check
  ([daily-driver.md](daily-driver.md#what-the-address-field-suggests-and-when)).
- The first real click after leaving full screen doesn't land; keys work.
- `tools/vm/check.py` times clicks by pixels, so it measures the VM's display; time inside the
  app instead.
- Quitting a dev build sometimes aborts with "A freed allocation is still referenced by a
  dangling pointer at exit" (partition_alloc_support.cc), as `BrowserMainParts::PostMainMessageLoopRun`
  frees a `BrowserContext`. One holder of that kind is fixed in branch `quit-after-download`:
  a profile's `Downloads`, our download manager delegate, is a member of its context, so it
  went before the base destructor shut the download manager down, which then called the freed
  delegate. Release builds crashed on it at Cmd+Q after a download (0.2.74, EXC_BAD_ACCESS in
  `DownloadManagerImpl::Shutdown`); `~Downloads` now leaves the manager and its items nothing
  pointing at it. If the dev abort never shows again after that lands, take this off; if it
  does, finding the holder takes a build with `enable_backup_ref_ptr_instance_tracer = true` in
  an out dir of its own, a near-full rebuild.
- On Android 17 a cold start now and then shows the frame colour and no shell, the app running.
  Android starts the shell's renderer, `NativeOnlySandboxedProcessService0:0`, kills it ten
  seconds later for a start timeout ("failed to attach"), and the browser hears nothing, so the
  shell's page waits for a renderer for good. It shows on a loaded emulator: once in the first
  start after install while a script polled adb hard, none in 24 quiet starts. Branch
  `shell-attach-renew` fixes it: the shell page watches each load on Android, and one whose
  renderer isn't ready after 15 s is made again, a new page with a new renderer (Go hears
  SHELL_CRASHED and waits for its ready). A shutdown and reload, the first try (`shell-attach`,
  4a58733e), can't work: content can't stop a launch it is still waiting on
  (`ChildProcessLauncher::Terminate` returns false while starting), so the reload went back to
  the stuck process. It has been seen working on the real failure: 0.2.76's release run on
  emu-37 (2026-11-17, `next76/attach.txt` run 1) had Android kill the shell's renderer for
  "failed to attach" at 10 s, the watch fire at 15.4 s, a new renderer start 23 ms later and
  the app ready at 15.5 s. There's no reliable way to bring the race on yet: it came under
  load (a script polling processes hard), not on demand. `tools/android-attach-check.sh`
  starts the app under such load and reads each run's log, passing only runs where the race
  came and the shell showed again; it says "inconclusive" when the race never came. Freezing
  the renderer instead (SIGSTOP) doesn't model the failure: one stopped after it bound its
  service blocks the browser's calls into it, so the GPU process's setup waits and the browser
  dies on "Timed out waiting for GPU channel" (0.2.76's run, runs 2 and 3), and one killed after
  it bound is heard as a crash and recovers without the watch. Once this lands, take the item
  off.
- Closing a tab (Cmd+W) takes Go's part of the span about 3.4 ms at 10 tabs and 3.8 at 50 on
  0.2.70 (`tools/bench/tabs.py`, 2026-11-16), against 0.3 to 0.7 in 0.2.64. It isn't Go's own
  work: that is 126 µs for an open and a close on `core/perf`'s rig, where the engine does
  nothing, and it doesn't grow with the tabs open. So it is inside the engine's `CloseTab`,
  which Go calls in that span. The likely cause: since 0.2.65 each tab has its own renderer,
  which bought about 12 MiB a tab, so closing one now tears its renderer process down inside
  that call. Timeline marks around `CloseTab` would prove it; tearing the renderer down after
  `CloseTab` returns is the fix, if 3 ms ever matters. The Go side's own part, a session
  saved twice per close, is gone (1e5b1932, and 5c9f4e58 in 0.2.70).

## Terminal shell

The UX pass of 2026-11-14 (owner: "terminal stays... but it gets a good research ux pass"):
steps 1 to 4 and every contract rule are on main, described in
[shells.md](shells.md#the-terminal-shell). Left:

- **Step 5, waiting for the owner to try steps 1 to 4** (he asked that it wait). Each piece,
  in Terminal's look:
  - The prompt as a command line: `:open <url>` (`navigate`), `:tab <url>` (`newTab` with
    `text`), `:split` and `:vsplit <url>` (a split, then the address), `:ws <name>` and
    `:ws new <name>`, `:group <name>` (`editGroup` on the window's group), `:close`,
    `:only`, `:zoom`, `:run <action>` (by name from the snapshot's `actions`, as Curve's
    Command Bar does), `:b <words>` to jump to a pane by title. History in the shell's
    profile data (Up, Ctrl+R), Tab to complete. Shift+Cmd+; (reads as Cmd+:) focuses it.
  - Workspaces shown one at a time or all, all by default: a pill at the strip's left with
    the workspace's colour and name; new tabs open in the one shown.
  - Go's tab groups as coloured brackets over their chips, the group's name on the bracket.
  - Pinned tabs (Go has them now) as favicon squares after the pill, never closed by `:only`.
  - The research and mocks: `project-b-ux-audit/terminal/` beside the repo (summary,
    research, audit, mocks.html and PNGs). An opt-in, unbound `tmshell.prefix` action for
    tmux users was proposed; the owner chose chords only.
- **Check in the real app:** the chips, Split down disabled under 321px, and rules 15 to 32
  have run only on the mock. The chords were checked with real keys in the VM on 0.2.64:
  none is taken by macOS.
- **Cmd+1 to 9 count tabs, the chips count windows.** Go's `tab.select` picks the Nth tab in
  the strip's order; a chip's number is its window's. Recommendation: leave it unless the
  owner finds it confusing; then Terminal's own `tmshell.window1`..`9` on Ctrl+1 to 9.
- The shared page parts (dialog, find bar, menu, downloads, prompt, notice) have the design
  system's look, not Terminal's square monospace; restyling them means Terminal's own copies.

## Site features (the site panel, Links to other sites, the ad blocker, Sparks)

How they work is in [site-features.md](site-features.md).

- The site panel is in Standard, Fox and Mobile (contract rule 33); Minimal goes straight to
  settings; Terminal and Curve don't have it yet.
- The ad blocker's list (`core/adblock/hosts.txt`) is a few hundred hosts kept by hand, with no
  cosmetic rules. A published list (EasyList's hosts) is the next step, once its licence fits.
- Links to other sites, later if wanted: separate settings for a page's navigations in place
  and for its popups; a popup let open hidden and closed after about a second, for sites that
  wait on `window.opener`; a general popup blocker counting in the same `popupsBlocked`.
- A phone's Copy Image and Share Image send a PNG made from the image as decoded, not the page's
  own file: a GIF loses its animation and a JPEG grows. Chrome sends the original bytes, which needs
  the renderer to hand them over (Chrome's `RequestImageForContextNode`), which content lacks.
- **The web's file and folder pickers** are off ([daily-driver.md](daily-driver.md#file-upload)).
  Before they come back they need a design agreed with the owner, and all of it built: our own
  question for reading and for writing, in every shell; a rule for which folders a site is never
  given; the answers shown in the site panel, to be taken back there, and how long they last; a
  save that keeps the file whole whatever happens on the way; and a real-app test of each on the
  Mac, Linux and Android.
- Sparks' editor is a plain text area, without highlighting; no sync, no enterprise lists.
- The translation catalogue is fetched as two files, `catalog.json` and `catalog.json.sig`
  (`core/translate/manager.go`), with no retry. GitHub can serve a new one with an old one for
  up to a minute after a publish; the block lists read one signed file instead
  ([fragility.md](fragility.md), "A new profile went an hour without block lists").

## Build, release and test tooling

- **Android: check switches and RowMenu with TalkBack on; uiautomator alone sees Chromium's
  reduced tree.** With no accessibility service on, Chromium sends Android its lighter tree:
  a switch reads as nameless (NAF), not checkable, and off even when on, whatever its
  markup (seen 2026-11-19 on Android 16, after every switch was named by aria-labelledby).
  The tester checks them, and the star, Pin and RowMenu findings, on one emulator with
  TalkBack already granted, so its first prompt doesn't take the screen.
- **Android: names read from other elements reach TalkBack empty until dd-a11y-names
  ships.** Our Chromium puts them in Android 16's supplemental description, which TalkBack
  doesn't speak on a control (docs/fragility.md "Switches named by other words heard with no
  name"). Switches keep aria-label after it ships, as UX decided on 2026-11-19
  (docs/design-system.md).

- The mock holds six connections per host, so four mock pages on screen hang a test
  ([shells.md](shells.md#testing-one)): serve the mock pages from a second host
  (`localhost` beside `127.0.0.1`).

- `tools/build.sh android` empties `/work/release` in the container before it takes
  `/work/.android-build.lock`, so a second session's APK build wipes the tree of one already
  building. Take the lock before the copy.
- A release keeps no symbols: the APK's library is stripped, and the unstripped one in the
  container's one `out/android` is replaced by the next Android build. Keep each release's
  `lib.unstripped/libproject_b_content.so` beside its assets, so a crash's BuildId can be read.
- On Android 10 (emu-29) a page's full screen leaves the navigation bar: it covers
  (0, 0, 1080, 2274) of a 1080x2400 screen. Seen in 0.2.69 and 0.2.76; Android 17 is right.
- The desktop and the emulators have no lock, unlike `out/` and the Android VM. Give
  `tools/test.sh android` and the drivers one (per emulator, and one for the desktop).
- The README's screenshots show the Standard shell from before 0.2.63: retake them from a
  release run (`tools/readme-shots.py`).
- Each checkout's `build/pb/` copy costs about 455 MB once `out/pb` is rebuilt. A merged
  worktree's copy can go with the worktree.

## Daily driver

What a browser needs to be used all day ([daily-driver.md](daily-driver.md)).

- **Bookmarks, next steps.** Bookmarks among the address bar's suggestions. Folders and
  import from Chrome, Edge, Brave, Arc, Firefox and Safari are built
  ([bookmark-folders.md](bookmark-folders.md), [onboarding.md](onboarding.md#built)); a
  bookmarks bar waits on the owner.
- **A paused download that carries on at the next start.** One paused when the app quits comes
  back as failed today, to be retried ([daily-driver.md](daily-driver.md#downloads)).
- **Folder tints from Go.** The native Mobile shell draws every bookmark folder in the icon
  colour, as the web shells' tints come from gulal in JS. Go could send each folder's tint
  with the bookmarks, so a native shell needs no gulal of its own (ux, 2026-11-19).
- **Retry keeps the name.** A download that starts over can take the next free name
  ("big (1).bin") when an earlier attempt's file is still there; it should reuse its own.
- **For the owner:** where a phone's downloads go. Built: the shared Downloads folder, so
  other apps and the Files app see them. The other choice is the app's own storage.
- **For the owner:** suggestions fetched from the search engine as you type. Left out by the
  owner's call; if wanted, a setting, off by default, since every keystroke goes to the engine.
- **For the owner** (row 12 of [daily-use.md](daily-use.md)): saved passwords and autofill,
  discussed with mocks before it is built, Standard and the Mobile web shell only.
- **Printing, later.** Headers and footers (the date, title, address and page numbers, as
  Chrome's option prints them) need Chromium's template page in our pak; backgrounds and a
  page's selection alone are the system panel's to offer, which it can't for a PDF.
- **Error pages in the native Mobile shell.** It draws a notice of its own; rule 32 exempts it
  until it draws Go's.
- **Printing on Linux.** Print… and a page's own print do nothing, and only the log says so
  (`engine/browser/printing_linux.cc`). It needs a dialog; until then the person should be told.
- **Passwords and translation in the native Mobile shell.** It never offers to save or fill a
  password, or to translate a page, and says nothing about it: its Kotlin handles none of Go's
  `passwordSave`, `passwordOffer` and translate messages. The web Mobile shell does all three.
- **Colour fields on the Mac and Linux.** A press on an `<input type=color>` opens nothing
  (`PageTab::OpenColorChooser` is Android's alone).
- **Client certificates.** A site that needs one can't be used, and its error page doesn't say
  why: none can be picked (`SelectClientCertificate` goes on without one).
