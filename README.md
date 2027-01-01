<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/lockup-dark.svg">
    <img src="docs/brand/lockup.svg" alt="Project B" height="56">
  </picture>
</h1>

**A browser in layers: a shell, a core and a renderer, each kept apart from the others by an
interface.** Swap the shell while you browse, and your tabs stay open. The aim is a working
interface for a full web renderer, so that one day the renderer can be swapped too.

**[Live demo](https://projectb.debkosh.com)** · **[Download](#try-it)** ·
**[Contribute](#contributing)** · **[Docs](#docs)**

<p>
<picture>
  <source media="(prefers-reduced-motion: reduce)" srcset="docs/readme/layers.jpg">
  <img src="docs/readme/clip.webp" width="100%" alt="The app on a Mac. The shell is picked from the View menu, Standard, Curve, Terminal, Fox, then Minimal, while a film keeps playing in the page. Then one site signed in twice in two workspaces, tabs split side by side, the Command Bar hiding the sidebar, a video floating over another tab, and the window coming apart into its three layers: the shell, the core and the renderer.">
</picture>
</p>

It's an experiment, used every day and still being built, not a finished product.
[Where it stands](#where-it-stands) says what is missing.

## Try it

**In your browser:** the [live demo](https://projectb.debkosh.com) is the real shell and the real
core, with a stand-in for the renderer. Nothing to install.

**On your device:** install once; from then on the app updates itself.

- **Mac** (Apple silicon): [download the DMG](https://github.com/debkosh/project-b/releases/latest/download/Project-B.dmg).
  Apple hasn't notarized the app, so macOS blocks its first launch: open System Settings, Privacy &
  Security, and choose Open Anyway.
- **Android** (10 or newer, arm64): [download the APK](https://github.com/debkosh/project-b/releases/latest/download/Project-B.apk),
  and allow your browser or file manager to install apps when Android asks.
- **Linux** (arm64, a beta): [install the Flatpak](https://projectb.debkosh.com/project-b.flatpakref).
  It doesn't have extensions yet, and it can come out a little later than the other two.

<details>
<summary>More on the Mac's first launch, and on Linux</summary>

**Mac.** Open the DMG and drag Project B to Applications. Instead of Open Anyway, you can clear
the download flag yourself:

    xattr -dr com.apple.quarantine "/Applications/Project B.app"

**Linux.** On Ubuntu, add Flatpak and GNOME Software's Flatpak support first, once (Ubuntu's own
App Center doesn't open Flatpak links). Debian, Fedora, Arch and KDE's own distros have them, or
they're one command away:

    sudo apt install flatpak gnome-software-plugin-flatpak

Then open the flatpakref: GNOME Software or KDE Discover shows the app, its permissions, and
Install. The first install also brings the shared Freedesktop runtime from Flathub, which Flatpak
asks to add. Or in a terminal:

    flatpak install --from https://projectb.debkosh.com/project-b.flatpakref

Flatpak updates it with your other apps.

</details>

## Highlights

Things people often ask a browser for:

- **Change the whole look, keep your tabs.** Five shells on the desktop: Standard, Curve,
  Terminal, Fox and Minimal. Switch from View, Shell, or write your own.
- **Workspaces.** Work and home in one window, each with its own cookies and sign-ins. On the
  desktop, pin the tabs you keep.
- **Split view.** Drag a tab into the page: any number of pages, beside, above or below each
  other. *Mac, in Standard and Curve.*
- **Video that comes along.** Leave its tab and it plays on in a small floating window. *Mac and
  Android.*
- **Tabs that sleep.** The ones you haven't looked at for a while give their memory back, and a
  Task Manager shows which use the most. *Mac.*
- **An ad blocker, built in.** It uses public lists you choose from, with a switch for each site.
  On the phone too.
- **Chrome extensions from the store.** Not every one fully works yet, and the app says so when it
  knows. *Mac.*
- **Your own scripts for a site.** We call them Sparks: userscripts that run on the pages they
  match.

## Three layers

Most browsers built on Chromium are a fork of the whole browser, with changes carried as patches
and rebased on every release. Project B starts one layer lower: it takes the part that loads and
renders pages, and everything above that is its own.

- **Shell: swap it today, while you browse.** It draws what the core tells it and sends back what
  you do. The shells are web pages, in Vue and Svelte; Android also has one in the system's own
  views.
- **Core: every decision, in Go.** Tabs, windows, profiles, history, downloads, settings and
  updates. It doesn't know which shell or renderer it has, and it is the same on macOS, Android,
  Linux and in the live demo.
- **Renderer: swapping it is the aim.** It loads and draws pages behind
  [one interface](docs/engine-interface.md). Two sit there now: the Chromium 160 content layer, and
  a mock one for development. A second real renderer is where this is heading, not something it
  does yet.

**No patches to the browser's code.** The only two we carry are small fixes to a build tool of
Chromium's ([tools/chromium-patches](tools/chromium-patches)). A new Chromium version means
fitting our adapter to it, not rebasing a fork.

## Where it stands

**Also working:** profiles kept apart, tab groups, bookmarks in folders, history, downloads,
printing, find in page, passkeys and saved passwords, permissions for each site, a warning before
sites known for malware or phishing, a popup blocker, and bringing your things over from another
browser. Sync between your devices is optional and [sealed on your device](docs/sync.md#who-can-do-what)
before it leaves; you can [run your own server](docs/setting-up-sync.md).

**Not there yet:**

- It runs on Apple silicon Macs, arm64 Android and arm64 Linux only. No Windows, no Intel Macs.
- The Mac app is signed with the project's own key, not notarized by Apple.
- Standard gets each feature first. The other shells can lack some of them.
- Some of Chrome's own checks on extensions [are missing](docs/extensions.md#checks-to-discuss).
- Extensions work only with Chromium, outside the shared interface.

The gaps, row by row: [docs/daily-use.md](docs/daily-use.md). Decided and not built:
[docs/todo.md](docs/todo.md).

## Contributing

**Issues and pull requests are welcome,** from a typo to a new shell.

- **Something broke, or a site looks wrong?** [Open an issue](https://github.com/debkosh/project-b/issues/new/choose).
  A page address and your version help most.
- **Something you miss?** Open an issue and say what you were trying to do.
- **Want to write code?** You don't need Chromium. The shell and the core run on a mock engine,
  with Go 1.26 or newer and Node:

      git clone https://github.com/debkosh/project-b
      cd project-b
      (cd shell && npm install && npm run build)
      (cd core && go run -tags sqlite_fts5 ./cmd/dev -shell ../shell/dist)

  The first start takes a few minutes, with nothing printed for part of it.
  Then open http://127.0.0.1:8765: the real shell and settings, over mock pages.

[CONTRIBUTING.md](CONTRIBUTING.md) has where things are, which tests to run and how a change gets
in. [docs/building.md](docs/building.md) builds the real app.

## Docs

- [docs/status.md](docs/status.md): where the project stands, and an index of every doc.
- [docs/engine-interface.md](docs/engine-interface.md): what a renderer must implement.
- [docs/shells.md](docs/shells.md): choosing, building and testing a shell.
- [docs/first-app.md](docs/first-app.md): the pieces, the boundary between Go and C++, the
  window, measurements, packaging.
- [docs/android.md](docs/android.md): the same browser on Android.
- [docs/design-system.md](docs/design-system.md): how the UI looks, for anyone drawing any of it.
- [docs/testing.md](docs/testing.md): the test groups and what each needs.
- [docs/logging.md](docs/logging.md): how every feature logs and times itself.
- [docs/updates.md](docs/updates.md) and [docs/releasing.md](docs/releasing.md): how an
  installed copy updates itself, and how a release is made.

More about the project: [debkosh.com/project-b](https://debkosh.com/project-b).

## Licence

MIT. See [LICENSE](LICENSE).
Chromium keeps its own licences. The app lists the licence of everything it is made of in
Settings, About Project B, Open source licences ([docs/licences.md](docs/licences.md)).
The field matching that finds sign-in fields is DuckDuckGo's
([duckduckgo-autofill](https://github.com/duckduckgo/duckduckgo-autofill)), used as published
under the Apache License 2.0: its licence is in
[core/forms/page/matching/LICENSE](core/forms/page/matching/LICENSE), and which version is
built in is in [SOURCE.json](core/forms/page/matching/SOURCE.json).
