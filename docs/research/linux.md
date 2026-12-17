# Linux

The spec for Linux, the first platform after the Mac and Android ([platforms.md](platforms.md)).
It builds on the three layers ([layers.md](layers.md)): Linux is a new wrapper, a new
`core/system` and a new window. Code starts once the layers work has landed and this spec is
agreed.

## Decided

- **Linux first, aiming at Ubuntu 24.04** (2026-11-19: "yes and yes").
- **Distro-agnostic: Ubuntu, Debian, Arch and KDE must work** (2026-11-19: "arc and debian
  and kde should work").
- **Every Linux build, arm64 and amd64, stays in container `pb` on this Mac** (2026-11-20:
  "no lets keep using the vm here"). Not bigboy: it has 4 cores, 16 GB and a 64 GB disk, and
  runs the shared services.
- **Only arm64 for now; amd64 builds and tests come later** (2026-11-20: "we can run amd64
  tests later... for now lets only focus on arm64 builds"). Nothing amd64 happens before
  step 7 of the order of work.
- **Linux releases only when he asks, and no Dev channel** (2026-11-20: "linux we can only
  build releases that too only when asked.."). One Flatpak branch, stable; the shell shows no
  channel switch on Linux. A Linux release isn't part of every release run: release runs one
  when he asks for it. Our own dev and test builds on the branch carry on in the tester's
  slots.
- **Release notes as the Mac's** (2026-11-20: "yes to same release notes as mac"). Flatpak owns
  versions and delivery; the notes are the Mac's `release-notes.md`, built into the shell, so a
  Linux build shows them with no change; no `min_version` on Linux.
- **Flatpak is the only Linux package** (2026-11-19: "flatpak itis"). No tarball, no `.deb`.
- **The app id is `io.github.sudiptadeb.project_b`** (2026-12-17: "No one is using linux now..
  go ahead"). The beta before it was `io.github.sudiptadeb.project-b`. The desktop's launcher portal
  names an installed site's file after it, with a part more, and takes a dash only in the last
  part, so under the old id no site could be installed (docs/web-apps.md). With nobody on the beta
  it was a fresh start: the old app gets no update, and its data isn't carried over. From here
  it never changes, or users stop getting updates.
- **Pure Go wherever possible**: the system layer talks D-Bus through `godbus/dbus`.
- **The shell draws the window buttons at the right; the menu strip is off by default**
  (2026-11-19, on ux's mocks: "looks good").

## What runs where

| | Today on the Mac | On Linux |
|---|---|---|
| Wrapper | `main.cc`, a Mac app bundle | `main_linux.cc`, one ELF binary with the engine linked in |
| Window | `window_mac.mm`, an `NSWindow` | an Aura window tree on Ozone (Wayland, or X11) |
| Window buttons | macOS's own | the shell's, top right |
| OS calls | `core/system` darwin (after layers) | `core/system` linux: portals over D-Bus |
| Child processes | the helper app | the same binary with `--type`, which never loads Go, started through zypak |
| Package | `.app` in a DMG | a Flatpak, from our own repository |
| Updates | Go swaps the bundle | Flatpak updates it; Go asks through the portal |

## 1. The build

- **Host.** Chromium's clang exists only for Linux on x64, so every Linux build happens in
  the amd64 container `pb` under Rosetta, as Android's does. arm64 is Chromium's supported
  cross-build from there, with the arm64 sysroot it downloads
  (`build/linux/sysroot_scripts/install-sysroot.py --arch=arm64`).
- **Proved on 2026-11-19.** Stock content_shell for Linux x64 built in `pb` with no new sync,
  no new deps and the sysroot that was already there: 37,961 steps in 3 hours 34 minutes.
  It ran headless and loaded a page.
- **Our output.** `out/linux-arm64` beside the Android tree in the container's `/work`,
  about 15 GB. `out/linux-x64` comes with amd64, in step 7.
- **Go.** `libcore` as a static archive with `GOOS=linux`, cgo through Chromium's clang and
  sysroot, as Android does. `engine/build_go.py` hard-codes darwin today; the layers work's
  step 6 (the three-piece build) makes it take the platform.
- **Priority.** A build reniced on the host, run in a slot from the tester as a one-time
  `amarit job` (never `amarit run`, which an amarit update restarts). A build on
  12 cores at full priority failed 0.2.109's Android run on 2026-11-19.
- **Rosetta.** Clang under Rosetta crashes now and then; `build-content-shell.sh` retries
  those steps.
- **amd64 in step 7, in `pb` too.** The same scripts, into `out/linux-x64`.
- **Codecs.** H.264 and AAC are built in, as on the Mac and Android: `engine-build.sh` sets
  `proprietary_codecs = true` and `ffmpeg_branding = "Chrome"`, so Chromium's own ffmpeg,
  linked into the engine, decodes them. Chromium's own Flathub Flatpak builds its codecs the
  same way, as its own extension. Flathub's `org.freedesktop.Platform.ffmpeg-full`, which
  ships no codec with the app, serves apps that link the runtime's libavcodec, which
  Chromium's media code doesn't by default (an unbundled build would, and would break as the
  two versions drift). His call, 2026-12-01: build them in, and check the licensing later
  (Open, 3). drive_first_app's `codecs` part checks they play, in the gate's headless run:
  a two-second clip of each, one codec to a file (tools/media, made by its make.sh), H.264,
  AAC and MP3 with Chromium's own VP8, VP9, AV1, Opus, Vorbis and FLAC, each one
  canPlayType answers and whose time moves on with frames or sound decoded.

## 2. The window

The engine's one big new piece, and its first exception ([layers.md](layers.md#the-exceptions-where-the-engine-still-touches-the-os)):
`window_linux.cc` beside `window_mac.mm`, behind the same calls from Go.

- **The tree.** One Aura window tree per top-level window, on Ozone. The shell's view on top,
  the pages' views below, and Go's regions (`WindowLayout.At`) decide who gets each press, as
  on the Mac. Content shell's Aura path (`content/shell/browser/shell_platform_delegate_aura.cc`)
  is the smallest example. Not Views: we don't use them on the Mac either.
- **Wayland and X11.** Go picks in `PBInit` and puts `--ozone-platform=wayland` or `=x11` on
  content's command line: Wayland when `WAYLAND_DISPLAY` is set (or `XDG_SESSION_TYPE` is
  `wayland`), X11 otherwise. That's Wayland on Ubuntu 24.04, Debian 13 and KDE Plasma 6, and
  X11 when that's the session. Content ignores `--ozone-platform-hint=auto`: the spike's
  content_shell took X11 under Wayland and quit, since the hint is read only in Chrome's own
  code. After the pick, one code path; Ozone hides the difference.
- **No title bar of the OS's.** We ask for client-side decorations: on KDE through
  `xdg-decoration`; GNOME never draws them. The shell draws the top row with minimise,
  maximise and close at the right.
- **Move and resize.** A drag on the shell's empty top row asks the compositor to move the
  window (Ozone's `StartWindowMove`, `xdg_toplevel.move` on Wayland). An invisible border of
  a few pixels around the window starts a resize (`xdg_toplevel.resize`). Double-click on the
  top row maximises. The compositor does the rest, so snapping and tiling work as for every
  other app.
- **What Wayland won't do.** An app can't place its own window or read where it is. A restored
  window gets its size back but not its place; on X11 it gets both.
- **The menu strip.** Off by default, with a "Show menu bar" setting. Alt shows it for a
  moment, and F10 opens the first menu. The shell draws it from Go's menus, so nothing new in
  the engine.
- **Input.** Keys, the input method (Wayland's `text-input-v3`, IBus or Fcitx on X11), the
  cursor, drag and drop and the clipboard are all Chromium's, through Ozone.
- **Size.** 1,500 to 2,000 lines, written once and reused by Windows, which also uses Aura.

## 3. Processes and the sandbox

- **Go only in the browser process, by another road than the Mac's** (decided 2026-11-20,
  with platforms). Linux has one binary, `project_b`: the wrapper with content and our
  adapter linked in. The Go core is `libcore.so` beside it, built c-shared as Android's is.
  `main` looks for `--type` first: a child process, which content always starts with it, goes
  straight into `ProjectBMain` and never loads Go. Only the browser process `dlopen`s
  `libcore.so`, fills `PBGoCalls` from it and calls `PBInit`, then content: main → `PBInit` →
  content, as on the Mac and Android. Every child is either this binary started fresh or
  forked from a zygote that was itself started fresh, so none maps Go. A `libcore.so` that
  won't load ends the start with a message saying which file and why.
- **Why not the Mac's layout.** The Mac's engine is a shared library that a main binary and a
  helper both load. On Linux that library doesn't link: Blink and V8 build their
  thread-locals for a program (`local-exec`), which a shared library outside a component build
  can't hold (19,005 references to `blink::g_thread_specific_`, 1,464 to V8's isolate ones,
  in the first link). Chromium's way out is GN arguments meant for CEF
  (`blink_heap_inside_shared_library`, and V8's monolithic build, which wants its startup
  snapshot inside the binary): every file that includes V8 or Blink built again, about 6 hours
  under Rosetta, and not certain to work. Linking content into both a main binary and a helper
  works, but the Flatpak would carry the engine twice, about 400 MB. The spike's own way, a
  helper with `FILE_EXE` pointed at it, worked only because content_shell is one binary.
- **Inside Flatpak, Chromium's sandbox can't make its own namespaces**, because bubblewrap
  already did. zypak fixes that: it makes Chromium believe its setuid sandbox is there, and
  starts each sandboxed child in a new Flatpak sandbox through the Flatpak portal. Chrome,
  Chromium, Brave, Edge and most Electron apps on Flathub use it, and it ships in the
  Electron and Chromium base apps. We start as `zypak-wrapper project-b`.
- **This removes Ubuntu's AppArmor problem.** Ubuntu 23.10 and later block unprivileged user
  namespaces; a Flatpak never needs them, so no AppArmor profile and no setuid helper.
- **zypak needs nothing for this**: no `ZYPAK_SANDBOX_FILENAME`, no other setting. Its spawn
  strategy starts each sandboxed child in a nested Flatpak sandbox (its own PID namespace)
  whatever binary the child is. The renderers carry Chromium's seccomp-bpf
  policy on top of Flatpak's filter. See the spike.
- **Headless tests outside a Flatpak**, in a container, run with `--no-sandbox`. That's for
  tests only; what users run is always the Flatpak.

## 4. `core/system` on Linux

Every call is a desktop portal over D-Bus, from pure Go (`github.com/godbus/dbus/v5`).
Portals are the same on GNOME, KDE and the rest, so one implementation covers all four
targets. The same calls work outside a Flatpak, which keeps headless tests simple.

| Call | On Linux |
|---|---|
| `OpenFile` | OpenURI portal, `OpenFile` |
| `RevealFile` | OpenURI portal, `OpenDirectory` (the file manager, the file selected) |
| `IsDefaultBrowser` | reads `x-scheme-handler/https` from `~/.config/mimeapps.list`, with read-only access to that one file |
| `AskDefaultBrowser` | no portal can set it: the shell explains where (GNOME: Settings > Apps > Default Apps; KDE: System Settings > Default Applications) |
| Notifications | Notification portal: title, body, icon and buttons; a click comes back as `ActionInvoked` |
| `NotificationsAllowed`, `AskNotifications` | the portal has no ask; the user turns them off in the desktop's settings. Always allowed from our side |
| `SetDockColor`, `OpenFullDiskAccess` | Mac only; nothing on Linux |
| Dark mode, accent colour | Settings portal, `org.freedesktop.appearance` (`color-scheme`, `accent-color`), and its change signal |
| Single instance (`core/instance`) | a Unix socket in `$XDG_RUNTIME_DIR/app/io.github.sudiptadeb.project_b/`, which every copy of our Flatpak shares |
| Links and files from the OS | the `.desktop` file declares `http`, `https` and HTML files, and the desktop launches us with them on the command line. A copy already running gets them through `core/instance`. So on Linux this needs no OS events and isn't an exception |
| Relaunch (`core/relaunch`) | the Flatpak portal's `Spawn`; after an update, amarit's, with the latest-version flag (see 5) |
| Updates | see 5 |

**The default browser is read as the app starts** (2026-11-22, GNOME 46, the real Flatpak).
`--filesystem=xdg-config/mimeapps.list:ro` bind-mounts that one file when the sandbox starts.
A file that didn't exist then is never seen, and the desktop's settings write a new file and
rename it over the old one, which the mount doesn't follow: the running app keeps reading the
file as it was. So `IsDefaultBrowser` is right as of the start, and a choice made in the
desktop's settings shows at the next start. Widening the permission to `xdg-config:ro` (every
app's settings) or asking the host through `flatpak-spawn --host` (a way out of the sandbox) cost
too much (platforms, 2026-11-22). `System.DefaultBrowserLive` is false in the Flatpak, so a window
coming to the front doesn't ask again, and the pages' words say the app notices at its next start.

**The device key and GNOME's keyring** (2026-11-24, Ubuntu 24.04, gnome-keyring 46, the real
Flatpak and probes in its sandbox). The device key is the Secret portal's secret for the app
(oskit/secret). When the login keyring is locked (a desktop that logs in by itself never
unlocks it), the portal's first request brings up GNOME's "Authentication required" dialog,
and the request waits on it. If the Request is closed while that dialog is up, gnome-keyring's
portal breaks once the person unlocks. That happens through `org.freedesktop.portal.Request.Close`,
or because the asking process exits, and the portal then closes its requests itself. From
then on every request answers code 2 within milliseconds ("Backend call failed: The operation
was cancelled" in the user journal), from any process, with the keyring unlocked, until
gnome-keyring restarts: logging out and in, or `systemctl --user restart
gnome-keyring-daemon`. The app can then seal and open nothing: an import skips its logins.
Each case was tried on its own, with gnome-keyring restarted between:

| While the dialog is up, the asker... | that request | later requests |
|---|---|---|
| waits; the person unlocks (3 minutes later) | the key | fine |
| waits; the person presses Cancel | fails | fine: the dialog comes back |
| closes the Request, keeps the pipe; then the unlock | the secret arrives, Response 0 | broken |
| closes the pipe, keeps the Request; then the unlock | 2 ("Broken pipe") | fine |
| exits; then the unlock | — | broken |

Request.Close itself gets no reply (it times out after 25 s) and leaves the dialog up. So:

- oskit/secret waits for as long as the dialog is up and closes nothing on its own: the app's
  request has no deadline (passwords' `keyring-wait`, verified with the dialog up 3 minutes).
  A caller that must give up closes the pipe, never the Request.
- Quitting the app while the dialog is up no longer breaks it: the app stays alive without a
  window until the dialog is answered, then exits, so the Request is never closed (seen on
  ub3). A crash or a kill still closes it, and so does any other app that closes its own
  request, which nothing on our side can stop.
- The dialog comes only when something needs the key: ten seconds after a start with sync on
  (passwords' `start-later`), or at a saved password, a passkey or turning sync on.
- The pages say "Your keyring is locked…" with Try again, and Learn more says why and that a
  keyring that never asks mends by logging out and in ([sync.md](../sync.md)); its Read more
  opens [help/keyring.md](../help/keyring.md), which also has the way without logging out:
  `systemctl --user restart gnome-keyring-daemon`, then Try again. An upstream
  report for gnome-keyring is drafted for Sudipta to file.
- KDE doesn't break this way: Plasma 6's ksecretd answered every later request in the same
  tries.

Through Chromium, not `core/system`:

- **Save as and the folder chooser.** `ui::SelectFileDialog` uses the FileChooser portal, so
  each desktop shows its own chooser. A Flatpak gets access to what the user picks.
- **Import.** Other browsers' profiles are hidden folders. The Flatpak gets read-only access to
  the known ones (`~/.mozilla`, `~/.config/google-chrome`, `~/.config/chromium`,
  `~/.config/BraveSoftware`, and Flatpak Firefox's `~/.var/app/org.mozilla.firefox`), so
  import finds them with no chooser. The chooser stays as the fallback.
- **Print.** Chromium's Linux print dialog is GTK's, and we don't load GTK. Either we load it
  for printing only, or the shell draws the print settings and Chromium sends the job to CUPS
  through the Flatpak's `cups` socket. The spike shows the socket works from inside the
  sandbox (CUPS answers on `/run/cups/cups.sock`); content_shell has no print dialog, so the
  dialog itself is still to decide. Until then Linux doesn't print.
- **Share.** Linux has no share sheet, so the shell offers Copy link instead.

Tests: the fake `system.System` from the layers work. For the D-Bus side, a session bus in the
container with a stub portal.

## 5. The Flatpak

- **How it's made.** A manifest names the runtime (`org.freedesktop.Platform`, the current
  release), the base app that carries zypak, our files and the permissions. `flatpak-builder`
  doesn't build Chromium: it copies in our finished `out/linux-<cpu>` files, so a Flatpak
  takes minutes.
- **Permissions** (`finish-args`): Wayland, with X11 as the fallback; the GPU (`dri`);
  PulseAudio, which also covers PipeWire; the network; IPC; CUPS; read-only `mimeapps.list`
  and the browser profiles in 4; `xdg-download` for downloads. Nothing else: the portals
  cover the rest.
- **On GitHub, no server of ours** (2026-11-19: "lets use github as the source of updates").
  The Mac already updates from GitHub Releases ([updates.md](../updates.md)).
  - **First: our repository on GitHub Pages.** The repository is a folder of static files
    (OSTree), signed with our own GPG key, sealed in the kosh. Release builds and signs it
    here and attaches it to the GitHub release; a small workflow publishes it to Pages.
    Pages through a workflow, not a branch, because git refuses files over 100 MB and the
    main binary is one.
  - Pages caps a site at 1 GB and asks for under 100 GB of traffic a month. The repository
    keeps the last three releases, and updates download only what changed, so that covers
    the early users.
  - **Later: Flathub, with our files on GitHub Releases.** Flathub's entry holds only the
    manifest; at install, Flatpak downloads our files from the GitHub release, as Chrome and
    Brave do on Flathub. Flathub carries the traffic, Releases has no cap, and the Pages
    repository can go.
  - Users install with one click from a `.flatpakref` file, in GNOME Software or KDE Discover,
    or with `flatpak install --from <url>`.
  - Ubuntu doesn't ship Flatpak, so there is one `sudo apt install flatpak` first; the install
    page says so. Debian, Arch and KDE's own distros have it or one command away.
- **Updates.**
  - **amarit owns them** (agreed with amarit, 2026-11-20): appupdate gets a Flatpak source,
    the module `amarit/flatpak`, with `godbus` in a module of its own, driving Flatpak's
    update portal. The plan is in amarit's `docs/design.md`, "Flatpak source for appupdate".
    The shell sees the same states and commands as on the Mac:
    - `UpdateAvailable` is ready to download; `Update` with its progress is downloading.
    - An update GNOME Software or `flatpak update` made while we run goes straight to ready.
    - An update that asks for new permissions fails with kind `needs-user`: it goes through
      the software centre.
    - The relaunch after an update is the Flatpak portal's `Spawn` with the latest-version
      flag, inside `amarit/flatpak`; the new copy waits for our single-instance socket.
    - A notification through the Notification portal offers Relaunch. amarit posts it
      itself, while `oskit/notify` is planned as the app's one notification stack (decided
      2026-11-22): the two are to meet later.
  - **Versions** (2026-11-22): the portal names commits, not versions, so the release
    publishes `repo/linux.json`, `{"stable": [{"commit", "version"}, ...]}` for every commit
    the repository keeps, inside the repository's folder: the same tarball and the same Pages
    deploy, so the two never disagree, and `flatpak-release.sh` fails when the stable ref's
    commit isn't in it. amarit/flatpak's `VersionOf(ctx, commit)` (flatpak/v0.11.1) asks
    `core/update`'s `Commits` for it, which reads the file again at most once a minute for a
    commit it doesn't know. A commit it can't name has no version, and every shell then says
    "An update is ready" and "Relaunch to update". The version also finds the release notes.
  - **The relaunch.** Spawn starts the new copies at once, each `--root --profile
    --after-update` (`relaunch.Copies.Args`), while the old ones are still quitting: with
    `--after-update` a copy waits up to 30 seconds for its profile's lock
    (`instance.ClaimAfter`) instead of handing itself over to the copy it replaces.
  - **What the person sees** (amarit's checks in pb-ubuntu, Flatpak 1.14.6, 2026-11-22):
    - The first self-update asks the person once: GNOME's Access dialog, "Allow … to update
      itself?", and `Update` waits on the answer. What KDE shows is still to see. Headless
      tests grant it beforehand: `flatpak permission-set flatpak updates <app id> yes`.
    - The portal's monitor polls every 30 minutes, so an installed copy hears of a release up
      to 30 minutes after it's published. Tests run the portal with `--poll-timeout=15`
      (`/usr/libexec/flatpak-portal --replace --no-idle-exit`).
    - A copy `Spawn` starts keeps the running copy's sandbox permissions, so a release that
      adds permissions takes effect at the person's next start; those go through the
      software centre anyway (`needs-user`).
  - **The split.** amarit owns updates and the relaunch after an update; `core/relaunch`'s
    `After` and the kqueue wait (`wait_darwin.go`) leave once project-b switches to it.
    project-b keeps `core/instance`, and `core/relaunch`'s `Copy`, `Self` and `Copies`.
  - amarit builds it at step 5 of 7, when our repository can raise `UpdateAvailable`, and
    tests it with us in the VM slot.
  - `core/update/bundle.go` (the Mac's folder swap) isn't used on Linux, and our own signature
    check isn't needed, since Flatpak checks the repository's signature.
  - The runtime updates by itself, with every other Flatpak.
  - **Release notes as the Mac's** (2026-11-20: "yes to same release notes as mac"): Flatpak
    owns versions and delivery; the notes are `release-notes.md`, built into the shell, so a
    Linux build shows the Mac's with no change. No `min_version` on Linux: Flatpak always
    offers the latest.
- **Fonts: the host's.** Flatpak shares the system's fonts with every app at
  `/run/host/fonts`, and the spike's pages drew Chinese from the host's Noto CJK once the
  host had it. We ship no fonts. A desktop install of Ubuntu brings Noto CJK; where a distro
  leaves it out (Arch installs no fonts at all), CJK shows as boxes in every app there, and
  the fix is the distro's package (`fonts-noto-cjk`, Arch's `noto-fonts-cjk`).
- **Size.** About 150 to 200 MB for us, plus the shared runtime, which most Linux desktops
  already have.

## 6. Testing

| Where | What | Runs |
|---|---|---|
| An arm64 container | the arm64 build, headless, at native speed | `tools/test.sh app` with our driver, Ozone headless |
| `deskrig-ub`: Ubuntu 24.04, GNOME, Wayland | the Flatpak, a real desktop | install, first run, driver, look |
| `deskrig-ubx`: the same on Xorg | the same, on X11 | the same |
| `deskrig-deb`: Debian 13, GNOME | the same | the same |
| `deskrig-kde`: Arch Linux ARM, KDE Plasma 6.8, Wayland | the same, and KDE's decorations | the same |
| Step 7: container `pb`, amd64 | the x64 build, headless | as the arm64 container |
| Step 7: the same Tart VMs | the amd64 Flatpak, its programs through Rosetta | install, first run, driver, look |

- Arch itself is x64 only; on arm64 the nearest is Arch Linux ARM, a separate project, and
  it stands in for Arch.
- amd64 is tested only from step 7: the x64 Flatpak in the arm64 VMs, its programs through
  Rosetta, or headless in `pb`.
- X11: `deskrig-ubx` is Ubuntu's Xorg session; runs there cover X11.
- ChromeDriver: Chrome for Testing has none for Linux arm64, so we build it from the same
  tree, or use only our own driver.
- **deskrig** has Linux targets since v0.2.0: the four `deskrig-*` VMs above, in the tester's
  Tart home. A test script changes only `--target`. What differs is in deskrig's
  `docs/linux.md` ("As built"): no fling on X11, `cmd` means Super, `type` knows only the US
  keyboard, and there's no record on Linux yet, only frames.
- The tester hands out the container, the slots and the VMs. The Ubuntu VM is `pb-ubuntu`
  in the tester's Tart home: 6 CPUs, 8 GB, 60 GB disk, made by `tools/linux/vm-setup-guest.sh`
  and started and stopped with `tools/linux/vm.sh`. It's the Linux session's slot while
  Linux is being built; stop it when not in use.
- No GPU in the VMs: Apple's virtualisation gives a Linux guest a 2D virtio-gpu only (no
  virgl), so Chromium blocklists it and draws in software. A real GPU test needs real
  hardware, such as a laptop.

## 7. Order of work

After the layers work lands, each step leaves the Mac and Android green:

1. **The spike** (done 2026-11-20, see Spike): stock content_shell for arm64, as a Flatpak
   through zypak, in the Ubuntu VM. Shows the cross-build, zypak with a separate helper,
   Wayland and the sandbox.
2. **Our engine and `libcore` for Linux arm64**, headless in the arm64 container: the app
   starts, our driver runs. It needs the window's tree, so that comes here (see the plan below).
3. **The window** on a real desktop: the top row, move and resize, the menu strip.
4. **`core/system` on Linux**, and the import permissions.
5. **The Flatpak and our repository**, updates through the portal. Done when, among the rest,
   no profile keeps its key in a file: step 4's Secret portal holds it.
6. **The four deskrig VMs** (they and deskrig's Linux target are ready), then a Linux release
   run, which release runs only when he asks: the build, the four deskrig VMs, and the Flatpak
   into our repository.
7. **amd64**, the first amd64 work: built in `pb`, tested headless there and through
   Rosetta in the VMs. Steps 1 to 6 are arm64 only.

About 5 weeks for one session, like the earlier estimate: the window is still the big piece,
and Flatpak takes the place of the `.deb` and AppArmor work.

### Step 2, the plan

Our engine and `libcore` for Linux arm64, built in `pb`, started headless, our driver running.
Nothing here changes the Mac or Android; each piece is its own commit.

**The build.**
- `engine/BUILD.gn` serves the Mac and Linux, the desktops: the `assert(is_mac)` goes, and
  what is the Mac's moves under `if (is_mac)`: the `.mm` files, the frameworks, `sqlite3`,
  `//sandbox/mac:seatbelt`, and the `-exported_symbol`/`install_name` and `@executable_path`
  link flags. Linux's are `$ORIGIN` for the rpath; `ProjectBMain` is already exported by its
  visibility attribute. Android keeps its own `engine/android/BUILD.gn`.
- The shell's pages: Linux builds no shell in `pb` (no Node there), as Android doesn't.
  `tools/build.sh linux arm64` builds `shell/dist` on the Mac first, and `build_go.py` copies
  all of it, the desktop's shells, into `core/shellfiles/dist`.
- `build_go.py` gains `linux`: `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=1`, a c-archive as on
  the Mac, `CC` Chromium's clang with `--target=aarch64-linux-gnu` and `--sysroot` the arm64
  sysroot GN already uses (GN passes both, as Android's passes clang and the NDK). Chromium's
  version goes in with `-X main.chromiumVersion`, as on the Mac. The Go is `pb`'s own
  `/usr/local/go`, x64, cross-compiling.
- `tools/build.sh linux arm64` does what `android arm64` does: its files staged in
  `/work/linux-release`, then copied into `pb`'s `/work/tree` under `/work/.android-build.lock`,
  then `gn gen out/linux-arm64` with
  `root_extra_deps = [ "//project_b/engine" ]` and `autoninja`. Run as an `amarit job`,
  reniced, in a slot from the tester. The spike's `out/linux-arm64` is reused: content is
  already built there.
- Linux and APK builds take turns on that lock: the tree and the `//project_b` links are
  shared, and two builds at once ran the VM out of memory on 2026-11-20. An APK build may wait
  for a Linux build, which can take hours, so Linux doesn't take the Mac's APK lock, whose
  wait gives up after 2 hours ([android.md](../android.md)).

**The engine's Mac-only C++, and what Linux gets.**

| Mac | Linux in step 2 |
|---|---|
| `window_mac.mm` | `window_linux.cc`: the Aura tree, the shell's view over the pages' views, Go's regions for each press. No top row, move or resize yet (step 3) |
| `browser_main_parts.mm` | `browser_main_parts_desktop.cc`, shared: Aura's screen on Ozone in place of the Mac's, then the same startup |
| `driver.mm` | its commands and screenshots move to `driver.cc`, shared; `driver_mac.mm` keeps the NSEvents; `driver_linux.cc` sends `ui::Event`s into the Aura tree the same way |
| `mac_app.mm` | nothing: no menu bar (the strip is step 3), no Dock |
| `printing_mac.mm` | a stub that says printing isn't there yet (open item 1) |
| `ProjectBMain`'s Seatbelt | nothing: the zygote's sandbox is content's own |

- One binary, and Go as `libcore.so` that only the browser process loads (3): the engine
  can't be a shared library on Linux. `engine/app/main_linux.cc` is the wrapper; children are
  the same binary with `--type`; `build_go.py` builds the Go core c-shared on Linux.
- Proved by four checks before step 2 is done: no child maps `libcore.so`, headless and
  under zypak in the Flatpak, for both zygotes, the renderers, the GPU process and the
  utilities; a `--type` process never loads it; a forced Go panic and a forced C++ crash in
  the browser process both end in our crash report, as on the Mac; and a missing
  `libcore.so` ends the start with a clear message, not a crash.
- Headless needs no window of the OS's: Ozone's headless platform gives Aura a surface, and
  the driver's screenshots are what content rendered, as on the Mac.

**The Go core.** Built for Linux with cgo off, everything but `core/cmd/lib` compiles today
except two gaps (`instance.Quit`, `relaunch`'s wait). Linux gets:
- `core/cmd/lib`: `switches_linux.go` adds the Ozone pick: `--ozone-platform=wayland` when
  `WAYLAND_DISPLAY` is set, `x11` when `DISPLAY` is, else `headless`; with the Mac's
  `--disable-in-process-stack-traces` (Go owns the crash signals there too) and the saved
  flags. `keys_linux.go`: no keychain, so a profile keeps its own key in a file in its
  folder. That is for development and tests only: step 4's Secret portal replaces it before
  any Flatpak reaches a user. `choose`, `exit`, `print`, `download_files` as the Mac's;
  `update_linux.go`: no updates yet (amarit's Flatpak source comes at step 5).
- `core/instance`: the Mac's flock and Unix socket work on Linux as they are, so
  `instance_darwin.go` becomes `instance_unix.go`; the socket goes in
  `$XDG_RUNTIME_DIR/app/io.github.sudiptadeb.project_b/` inside the Flatpak (3), the user's
  temporary folder outside it.
- Relaunch: release is moving project-b to amarit's `amarit/relaunch` (`After`,
  `WaitExited`), keeping only `core/relaunch`'s `Copies`. So Linux's wait, `pidfd_open` and
  `poll`, goes in amarit, and `update_linux.go` ("no installer") follows the new
  `update_android.go` once that switch is on main.
- `core/system/platform`: `platform_linux.go`, every call answering as "not on this system",
  so the managers run; the portals are step 4. Import finds no browsers yet (`browserdata`'s
  `_other.go`), also step 4.

**Where it runs.** An arm64 Ubuntu 24.04 container in `pb`'s colima VM, native speed, no
Rosetta: `pb`'s `/work` mounted read-only, Chromium's runtime libraries and fonts installed,
`--no-sandbox` (a container gives no user namespaces; the Flatpak's sandbox is the VMs').
`tools/test.sh app` there runs `drive_first_app.py`'s parts that aren't the Mac's own
(driver, browsing, settings, timeline, cookies, visible, windows, empty, move, shells,
internal, links). ChromeDriver for Linux arm64 doesn't exist as a download, so
`drive_chromedriver.py` waits for one built from the tree, after the milestone.

**Done when** `tools/build.sh linux arm64` builds the app, it starts headless in the arm64
container, shows the shell and a page, and those driver parts pass, with the Mac's app suite
and Android's still green.

### Step 2, where it stands (2026-11-20)

- **Built.** `tools/build.sh linux arm64` builds `project_b` (361 MB) and `libcore.so` (19 MB)
  in `pb`, about a minute for a change to our code. Until release's switch to amarit's updater
  is on main, two Go files are stand-ins kept out of git: `relaunch`'s Linux wait and
  `update_linux.go` ("no updates").
- **Headless, the planned driver parts pass** in the arm64 container
  (`tools/linux/headless.sh`): 256 checks, and 8 skipped as the Mac's own window parts (its
  buttons, title bar, drag region and frame curve). One timeline check failed once in four
  runs and now shows the spans it fails on.
- **The one binary's four checks pass** (`tools/linux/check_one_binary.py`): no child maps
  `libcore.so`; a `--type` process never loads it; a Go panic and a C++ fault in the browser
  process each leave `crash.log` and the next start says so; a missing `libcore.so` is a
  message. In the Flatpak under zypak, on Ubuntu's GNOME Wayland, the browser process alone
  maps it: both zygotes, the GPU and utility processes and the renderers don't
  (`spike-guest.sh core`), and the renderers are in the sandboxed zygote's own PID namespace
  with two seccomp filters.
- **The Mac and Android stay green** from this branch: the Mac app suite passes but for the
  check that needs the packed app, which only release's run has; the APK builds.
- **Found on the way:**
  - Blink drops a page's input until its first paint, which headless Linux, drawing in
    software, can reach after `app.ready`. The tests wait for `shell.on_screen`.
  - `GOOS=android` counts as `linux` to Go, so the Linux-only Go files say `!android`.
  - Settings and Quit had no keys on Linux; ux chose `Ctrl+,` and `Ctrl+Shift+Q`.
- **Seen in the VM at the end of step 2**, and found in step 3:
  - On GNOME Wayland the page drew but the shell didn't (`linux-step2/flatpak-wayland.png`).
    Aura raises a window it activates over its siblings: the pages' holder, activated when a
    page took the keyboard, rose over the shell's. The holders now sit under one view of their
    own, which is all that activation raises. The headless runs couldn't see it: the driver's
    screenshots copy each view's surface, not the window.
  - On X11 through XWayland no window showed. That was the Flatpak, not the window:
    `--socket=fallback-x11` gives the app X11 only when there's no Wayland, so a Wayland
    session's Flatpak run told to use X11 had no X server to reach. Outside the Flatpak, and
    in an Xorg session, X11 works.

| GNOME Wayland, a page opened at start | X11 through XWayland: the OS's title bar is still on |
|---|---|
| ![](linux-step3/wayland-shell-and-page.png) | ![](linux-step3/x11-os-title-bar.png) |

### Step 3, the plan

The window on a real desktop: GNOME Wayland (`deskrig-ub`), GNOME on Xorg (`deskrig-ubx`),
Debian 13 GNOME (`deskrig-deb`), and KDE Plasma on Arch Linux ARM (`deskrig-kde`).

- **Done in the code, to check on each desktop:** the window's holders under one view of their
  own, so activation never lifts the pages over the shell; no frame of the OS's
  (`SetUseNativeFrame(false)`: client-side decorations on Wayland, none from the window manager
  on X11); a drag area moves the window through the compositor, a 6 px border resizes it, a
  double-click maximises or restores, and a right-click opens the desktop's window menu.
- **Checks:** headless, the window's views stay in order once a page has the keyboard
  (`drive_first_app.py`, Linux). On a desktop, `tools/linux/check_real_window.py` installs the
  Flatpak bundle through deskrig, runs `real_window_guest.py` in the session, and compares a
  deskrig shot of the window with the driver's composed view: blank, or different past a limit,
  fails.
- **Then:** the top row's look and the buttons at the right, and the menu strip, to ux's mocks
  and the design system, reviewed by ux; shots from all four desktops to platforms.

### Step 3, where it stands (2026-11-22)

Done, reviewed by ux, on the four desktops in clones of deskrig's VMs (`pb-flat-ub2`, `-ubx`,
`-deb`, `-kde`):

- **The real window** passes `tools/linux/check_real_window.py` on all four: the window isn't
  blank, and matches the driver's composed view (mean difference 0.0). Its shots are
  [linux-step3/window-*.png](linux-step3/). The guest opens its page as a link would: a real
  Wayland desktop's input method takes only the compositor's keys, so the driver's typed keys
  never reach a field there.
- **The window's own buttons** end the top row in every desktop shell off the Mac
  (`ui/WindowButtons.vue`, `.svelte`); Glide's sit in its sidebar's top row until it has a
  Linux frame.
- **The menu bar** (`ui/MenuBar.vue`, `.svelte`), ux's spec: off by default, Settings >
  Appearance > Show menu bar keeps it inside the frame's band; Alt alone shows it for a moment
  over the first row, F10 opens File. Go detects the Alt tap from the modifiers the window
  now reports (`window_linux.cc`, as the Mac's flagsChanged), resets it when a window gains
  focus, and sends the whole bar (`commands.BarMenu`): the Mac's app menu's items go to File
  (Quit), Edit (Settings) and Help (About). Shots on GNOME: `linux-step3/menu-bar-gnome-*.png`.
  `shell/e2e/menu-bar.cjs` walks all five desktop shells on the mock as Linux.
- **Mac wording** off the Mac: the crash notice names the log's file, Import says "this
  computer", About has no Updates from, Glide's hints use Ctrl and Esc.
- **The profile** is in `$XDG_DATA_HOME/project-b` (Flatpak keeps it), and a listed profile's
  key comes from the desktop's Secret portal (GNOME Keyring, KWallet); a release's repository
  is kept only once the app installed from it passes `restart_check.py`.

Left for step 4: "System" theme follows the desktop through the Settings portal (on GNOME it
stays light today), and the rest of `core/system`.

### Step 4, the plan

Step 4 is `core/system` on Linux (section 4's table), all from pure Go over D-Bus
(`github.com/godbus/dbus/v5`, already in `core/go.mod` for the Secret portal in
`oskit/secret/secret_linux.go`, which shows the portal Request/Response pattern).

1. **Dark mode first** (ux wants shots of "System" following GNOME's dark mode). Today the
   engine reads `ui::NativeTheme::...preferred_color_scheme()` (`window_linux.cc` Dark(),
   `content_browser_client.cc`), which knows nothing of the desktop on Linux without GTK.
   - Go: `system/platform/platform_linux.go` reads `org.freedesktop.portal.Settings`
     `ReadOne("org.freedesktop.appearance", "color-scheme")` (0 none, 1 dark, 2 light) and
     watches `SettingChanged`; a missing portal means light.
   - A new engine call, appended at the end of `PBEngineCalls` (`engine/abi/pb_abi.h`):
     `set_system_dark(int dark)`, null on the Mac and Android; Go's `engine.Engine` gets
     `SetSystemDark(bool)` (native in `core/cmd/lib/main.go` with a `call_` helper as
     `call_focus_shell`; no-op in `core/mockengine` and `core/perf/rig.go`).
   - The engine sets `ui::NativeTheme::GetInstanceForNativeUi()` and `GetInstanceForWeb()`
     `set_preferred_color_scheme(kDark|kLight)` and calls `NotifyOnNativeThemeUpdated()`
     (as `engine.cc` around line 775 does), so pages' `prefers-color-scheme`, the shell's
     `theme.js` and the window's frame follow.
   - Check on GNOME (`gsettings set org.gnome.desktop.interface color-scheme prefer-dark`)
     and KDE; shots to ux. The mock can't show it; a Go test fakes the portal's answer.
2. Then the rest of section 4's table: OpenURI (OpenFile, RevealFile), notifications (the
   Notification portal, ActionInvoked), IsDefaultBrowser from `mimeapps.list`, the accent colour.
3. Step 5's remaining piece is amarit's Flatpak update source (amarit's docs/design.md).

### Steps 4 and 5, where they stand (2026-11-22, resume here)

- **Dark mode** is in: Go reads the Settings portal (`portal_linux.go`, WatchDark) and the
  engine's `set_system_dark` makes it Chromium's colour-scheme override, so the frames repaint
  and the pages, the shells among them, follow. Its Go test passed on pb-ubuntu against a fake
  portal; `tools/linux/check_dark_mode.py` checks it on GNOME and KDE, with shots for ux, and
  is still to run.
- **Opening files, the default browser, notifications and the device key** move to oskit
  ([oskit.md](../oskit.md)): the Linux halves are written (open and secret on branch
  `oskit-linux`, notify in oskit), and their tests passed on pb-ubuntu. Until oskit is on main,
  Linux's OpenFile and RevealFile only log, and IsDefaultBrowser is false; once it is,
  `core/system/platform` becomes the adapter onto it and `core/keys`' Secret-portal code goes.
- **The default browser's words** (ux's): no button on Linux; the line names GNOME's or KDE's
  settings (`Desktop()`), and every desktop asks again as a window comes to the front.
- **Updates** (step 5) are in: amarit/flatpak (section 5). `tools/linux/update_check.py`
  updates the real Flatpak end to end from a local repository in pb-ubuntu: 6 of 7 runs
  passed; the one failure, the first run after boot, had no new copy after Relaunch, and the
  check now prints the serving portal's environment to find out why (amarit's guess: a
  portal systemd started with no display, so the spawned copy had none).
- **Checked on desktops** (2026-11-22): dark mode on GNOME and KDE (ux approved the shots);
  the update notification's Relaunch, clicked on GNOME on a fresh boot; single instance and
  links from the OS on both (core/instance's socket in `$XDG_RUNTIME_DIR/app/<id>`, the
  `.desktop` file's `%U`); the stock portal gives a spawned copy the session's display.
- **0.3.10, the first beta** (2026-11-24, from the live flatpakref). On KDE, importing a
  passwords file while KWallet asks no longer freezes the window, whether it's a new wallet or
  opening a closed one; the full restart check passed 13 of 13. GNOME: a fresh install passed 13
  of 13. 0.3.9 has no Linux updater (the Flatpak one came in 0.3.10), and GNOME Software updated
  it to 0.3.10 by itself a minute after the install; a restart had it on 0.3.10 with its tabs.
  The app's own update and Relaunch are first checked from 0.3.10 to the next release. The
  release's bundle used to install its remote with no-gpg-verify; `flatpak-release.sh` now gives
  it the key and fails a bundle whose remote doesn't check signatures.
- **The software centres' screenshots** (`tools/linux/appstream_shots.py`, ux's set and
  captions): Standard, Glide and the welcome, in the metainfo from the site's
  `linux/screenshots/`; Glide's was retaken on 2026-11-23, once a fresh profile's Main workspace
  started in the logo's teal.

How the Linux work runs (rules from this branch's sessions):
- Build: `tools/build.sh linux arm64` (amarit job; container `pb`, build lock), then
  `tools/linux/flatpak-release.sh` in pb-ubuntu (`tools/linux/vm.sh start|stop`): signed repo,
  bundle and `.flatpakref` in `build/linux/`, kept only if `restart_check.py` passes. The
  signing key is `$KEYKOSH_ROOT/project-b/flatpak-repo-signing.asc`; the script empties
  `~/pb-release` on the VM. It refuses a version the published `repo/linux.json` already
  lists, since a rebuild under it would offer "0.3.10 is ready" to people on 0.3.10. A check's
  build of main, never published, runs it with `PB_FLATPAK_CHECK=1`.
- Desktops: clones `pb-flat-ub2` (GNOME Wayland), `pb-flat-ubx` (GNOME Xorg), `pb-flat-deb`
  (Debian, 20 GB disk), `pb-flat-kde`, `pb-flat-ub3`. The tester owns them: ask before every
  VM start, one at a time; each start opens a window on the Mac's desktop and can cover
  release's runs. `deskrig --target <vm> run -- sync` before every `deskrig vm stop`, which
  doesn't flush the guest's disk; stop deskrig's `capture-serve` by its pid after.
- `deskrig run` has the session's `XDG_SESSION_TYPE` and D-Bus but no `WAYLAND_DISPLAY` or
  `DISPLAY`; start apps from the GNOME search (Super, type, Enter) or set them.
- The keyrings, so `restart_check.py` seals with no question. pb-ubuntu's login keyring has
  an empty password (`vm-setup-guest.sh`). In pb-flat-kde, kdewallet has an empty password
  (2026-11-24, the tester's yes): with the old wallet's files in `~/.local/share/kwalletd/` removed,
  the first request opens KWallet's wizard; choose Blowfish, Finish, leave both password
  fields empty, OK, and Yes to "Low Password Strength". Plasma 6 here serves the wallet from
  ksecretd, not kwalletd6, and keeps it open while ksecretd runs (Secret Service says Locked
  even so); `pkill -x ksecretd` closes it for real, and D-Bus starts it again on the next
  request. pb-flat-ub3's login keyring has a password, the VM user's, as a person's does: unlock it
  in GNOME's dialog while the request waits, and if a check stopped while the dialog was up,
  restart gnome-keyring first (section 4).
- Linux releases only when Sudipta asks; a release hands release the four files in
  `build/linux/` to replace or attach, and Pages serves the newest release's.

## Spike (2026-11-20)

Step 1 of 7: stock content_shell for Linux arm64, none of our code, as a Flatpak through
zypak, in `pb-ubuntu` (Ubuntu 24.04 arm64, GNOME on Wayland). The scripts are in
`tools/linux/`; the pictures are in [linux-spike/](linux-spike/).

### What worked

- **The arm64 cross-build** in container `pb`, with the arm64 sysroot (Debian bullseye) and the
  `out/linux-x64` args plus `target_cpu="arm64"` (`build-content-shell.sh arm64`).
- **The Flatpak**: runtime `org.freedesktop.Platform` 26.08, base `org.electronjs.Electron2.BaseApp`
  26.08 with its zypak, started as `zypak-wrapper content_shell` from `/app/bin/project-b`
  (`io.github.sudiptadeb.project_b.yml`, `stage.sh`, `project-b.sh`). The section 5
  permissions are all in, and the dock shows our icon from the `.desktop` file.
- **Wayland**, with `--ozone-platform=wayland` (see 2: content needs the pick made for it).
- **A page loads** ([wayland-page](linux-spike/wayland-page.png)).
- **The sandbox.** Every child is in Chromium's sandbox as zypak arranges it:

  | Process | Runs | Seccomp filters | PID namespace |
  |---|---|---|---|
  | browser | main binary | 1 (Flatpak's) | the app's |
  | zygote (unsandboxed), GPU process, network service | helper | 1 | the app's |
  | zygote (sandboxed), renderers, storage service | helper | 2 (Flatpak's and Chromium's) | its own, nested |

  `Seccomp: 2` and `NoNewPrivs: 1` everywhere. The renderers sit in a PID namespace of their
  own, started through `bwrap` by zypak's spawn strategy. The network service is unsandboxed
  by Chromium's design on Linux (`--service-sandbox-type=none`), as in Chrome.
- **The separate helper**, with one line of ours. (Step 2 then found our engine can't be a
  shared library on Linux, so it has one binary instead: see 3.) Without it, `--browser-subprocess-path`
  moves only the directly launched children (the network service) to the helper; the zygote,
  and so the renderers, the sandboxed utilities and the GPU process, run the main binary. With
  `FILE_EXE` pointed at the helper (`spike-helper-exe.patch`, a spike-only change to
  content_shell), every child's `/proc/<pid>/exe` is the helper and no child maps the main
  binary. zypak needs nothing for it.
- **Move, resize, maximise**: a drag on the top row moved the window, a drag on its corner
  resized it, a double-click maximised it, all done by the compositor
  ([moved](linux-spike/moved.png), [resized](linux-spike/resized.png),
  [maximised](linux-spike/maximised.png)).
- **CUPS from the sandbox**: `--socket=cups` works; CUPS answers on `/run/cups/cups.sock`.
- **The host's fonts**: with Noto CJK on the host, the sandbox draws Chinese
  ([host-cjk-font](linux-spike/host-cjk-font.png)).

### What didn't

- **The GPU, in the VM.** Apple's virtualisation gives Linux a 2D virtio-gpu with no virgl.
  Chromium blocklists it (WebGL 1 and 2 blocklisted). With `--ignore-gpu-blocklist` the GPU
  process loses its context and restarts in a loop. With `--enable-unsafe-swiftshader`, WebGL 2
  runs on ANGLE, Vulkan and SwiftShader inside the sandbox
  ([webgl-swiftshader](linux-spike/webgl-swiftshader.png)). A real GPU needs real hardware.
- **The GPU process has no Chromium seccomp under zypak**: it logs "InitializeSandbox() called
  with multiple threads" and keeps only Flatpak's filter. In the VM it ran on software, so
  this is to check on real hardware (Open, 2).
- **Printing can't be tested with content_shell**: `window.print()` returns at once with no
  dialog ([print](linux-spike/print.png)). Only the CUPS socket is shown.
- **`--ozone-platform-hint=auto`** is ignored by content: X11 was picked under Wayland, and
  with no X server it quit.
- **Rosetta**: Chromium's x64 clang died from a signal twice (exit -1, a few seconds into a
  step) in 77,544 steps, about once every 39,000. `build-content-shell.sh` builds on with
  `-k 0` and retries when every failure is such a crash.

### Numbers

| | |
|---|---|
| arm64 build, from nothing | 77,544 steps, 6 h 26 min over three runs (2 h 20, 2 h 16, 1 h 50), reniced to 15 beside release's Android runs; x64 took 3 h 34 |
| `out/linux-arm64` | 14 GB |
| A one-file change and relink | about 1 min |
| `flatpak-builder` | 11.6 s, copying only |
| The Flatpak | 754 MB of files, 411 MB installed: content_shell (370 MB, test code linked in) and its copy as the helper are one object in OSTree |
| The Ubuntu VM | 12 GB on the host's disk after setup |

### What changes in the spec

Done above: Go picks Wayland or X11 in `PBInit` (2); zypak needs nothing for our children (3),
though step 2 then found the Mac's helper layout can't link on Linux, so Linux has one binary
and Go loaded only in the browser process (3); the CUPS socket works (4); we rely on the host's fonts
(5); the VM slot and no GPU in VMs (6); every Linux build stays in `pb`, reniced in the
tester's slots, with Rosetta's clang crashes retried by `build-content-shell.sh` (1).

### Setting up the Ubuntu VM

`tools/linux/vm-setup-guest.sh` on `ghcr.io/cirruslabs/ubuntu:24.04`. Two things it fixes: our
network lets only 443 out with no IPv6, so apt uses https over IPv4; and
`ubuntu-desktop-minimal` without recommends leaves a netplan file that gives the network to a
NetworkManager that isn't installed, so the VM boots with no network until it's masked.
Pictures come from Tart's VNC server (`vm.sh vnc capture`), so no window opens on the Mac;
`tart run --vnc` opens Screen Sharing by itself, and `vm.sh start` closes only that one.

## Open

1. **Printing**: GTK only for print, or our own print settings (4). The CUPS socket works
   from the sandbox; the choice needs our engine, since content_shell has no dialog.
2. **The GPU process's sandbox under zypak**: no Chromium seccomp in the spike's VM, on
   software GL. Check on real hardware whether Chrome's Flatpak is the same.
3. **Codec licensing**: H.264 and AAC are built into the Linux build (1, "Codecs"). Check
   their licensing before wider Linux distribution.

## Sources

- [zypak](https://github.com/refi64/zypak): how it works, its spawn strategy, its settings.
- [Flatpak portal update monitor (ashpd)](https://docs.rs/crate/ashpd/latest/source/src/flatpak/update_monitor.rs),
  [An update on Flatpak updates](https://blogs.gnome.org/mclasen/2018/11/26/an-update-on-flatpak-updates/).
- Chromium 155: `content/shell/browser/shell_platform_delegate_aura.cc`,
  `build/linux/sysroot_scripts/install-sysroot.py`, `tools/clang/scripts/update.py`.
