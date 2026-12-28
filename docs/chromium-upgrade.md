# Upgrading Chromium

`tools/chromium-upgrade.sh` runs the first two steps below with the fetch and the build; the
section after the list says how. By hand, this is what to run when a new version of content
is taken, besides the build itself. Each step's own doc has the detail; this is the list, in
order.

1. `python3 tools/web_features_bump.py`: what the web-features registry lacks and what it names
   that Chromium dropped ([web-features.md](web-features.md), "After a Chromium bump"). It
   compares with the hooks table, so it goes before the next step, and it needs no build.
2. `python3 tools/gen_hooks.py` against the fresh `out/pb`: content's hooks as Go knows them
   ([content-hooks.md](content-hooks.md), "When Chromium is upgraded"). Check the result in and
   rebuild.
3. `tools/form-matching.sh update`: DuckDuckGo's latest field matching, which finds a page's
   sign-in fields ([password-autofill.md](password-autofill.md), "Detection"). It is checked
   in a real Chromium, so it is measured again on the new one: the script prints the scores
   before and after. Then `tools/test.sh mock`, and commit the three files it names.
4. What Chrome sets in its own code, by reading. Content gives an embedder its defaults and
   leaves the rest to it, so a thing Chrome has on can be off in ours with nothing failing.
   Compare the new version with ours in four places: Chrome's start-up
   (`chrome/app/chrome_main_delegate.cc`), the settings it gives a profile's and the system's
   network (`chrome/browser/net`), its answers to content
   (`chrome/browser/chrome_content_browser_client.cc`), and the delegates it hands content. For
   each difference, write down what a person would notice or lose without it and what it takes
   to have it, and send that list to the orchestrator. Within a major, the diff of those files
   between the two versions is enough.

## tools/chromium-upgrade.sh

One command moves a checkout and the Chromium tree it builds on to another version: the newest
Stable by default. A person runs it and answers it.

What he asked for, 2026-11-24: "a new security release should not ideally need an llm or
human to do manual stuffs... if our architecture holds this should be possible"; "the
upgrade is manually triggered, we can later build notifications".

His decisions, 2026-11-24:

- "no work trees involved in this... a human is gonna run that... so we bump the current
  stuff and not work trees"; "we do not have to complicate right now with vm builds".
- "build one platform build at one go... if another platform is supported the script takes a
  param". Mac only for now; Android and Linux are a param each, later.
- "I need to be able to interact with the script... it first tells me we are currently on this
  and this is available as stable... we can build in these platforms from here".
- "we should just be building the engine and down parts... rest should theoretically be
  working... so testing also should be only for the engine interface; if the interface is
  good then we should be good."
- Where it runs, agreed with release, 2026-12-12: a worktree of its own whose `chromium` and
  `depot_tools` link to the main checkout's, as every worktree's do. The tree it moves is the
  one shared tree all the same; the main checkout stays on main and clean, since release
  publishes from it. Before the yes, release says nothing is left to publish on the old
  version: from the fetch until the branch lands, main can't build.
- It commits nothing; it ends with what changed, and a person commits it with the Notes line.
- On moving Android and Linux too, rather than a Mac-only release, 2026-11-24: "i would say
  we upgrade everyone".

### Running it

    tools/chromium-upgrade.sh [platform] [version]

It talks first and changes nothing before a yes:

    Project B is on Chromium 155.0.8059.41.
    Newest Stable is 158.0.8127.89, out 2026-11-24 (chromiumdash, Mac).
    From this Mac you can build: mac. Not yet in this script: android linux.
    ChromeDriver: 158.0.8127.89.
    Platform [mac]:
    Upgrade mac to 158.0.8127.89? [y/N]

The newest Stable is chromiumdash's for Mac. ChromeDriver is the exact version when Chrome for
Testing has its file (its list lags the files), else the newest of the same major, which
drives any browser of its major. Every step prints what it does and keeps its log in
`build/chromium-upgrade/<version>/`. A stop prints `RESULT=stopped <step>: <why>`; fix the
cause and run the same line again, and it carries on (a fetched tree isn't fetched again, and
the build is incremental). The end is `RESULT=ok <version>` and `git status` of what changed.

### First, for a new major: check

    tools/chromium-upgrade.sh check [version]

It says what will need a person before anything moves, so the adapter's work can be done while
others still build on the old version, and the shared tree is held for less. It fetches a copy
of the folders it reads into `build/chromium-upgrade/check/src` (3 GB, about 5 minutes, as
archives from googlesource) and takes no lock. Then, each with its log in
`build/chromium-upgrade/<version>/check-*.log`:

- `web_features_bump.py` and `pak_check.py` on the copy, as the upgrade runs them later;
- `tools/chromium_moved.py`, which compares every Chromium header, Java class and GN target
  `engine/` names with the shared tree's: the declarations of names we use that went or read
  differently, as they were and as they are, and the files and targets that are gone.

It ends `RESULT=ok`, or `RESULT=person` and which of the three found something. It reads text,
so the compiler still has the last word; other repositories (v8, skia, crashpad) aren't in the
copy, and it counts what it left out.

A platform's Stables can differ in their last number and not in their source: 160.0.8195.19
(Mac) to .35 (Android) is four commits, each only the version's. `CHROMIUM_VERSION` is one for
all, so compare first, at
`https://chromium.googlesource.com/chromium/src.git/+log/<one>..<other>`, and take the Mac's
when nothing else is between them: it has a ChromeDriver of its own.

### The version lives in one file

`CHROMIUM_VERSION` at the root, one line, as `VERSION` is for the app. The fetch scripts,
`fetch-extensions.sh`, `drive_chromedriver.py`, `package.sh`'s bundle version and
`requirements.prompt` read it; `android-content-fetch.sh` is given it by its caller (`TAG=`).
`tools/build.sh` stops when the tree's `chrome/VERSION` is another version, which is what keeps
the one place true. The generated hooks' headers carry the version gen_hooks.py read; docs
that record a past measurement keep theirs.
The README's architecture diagram names the major too ("Chromium 158 content"): the script
writes it with the version, and `tools/test.sh mock` fails when the two differ, after 0.3.11
shipped with the README still saying 155.

### The developer tools

`engine/browser/devtools_screens.cc` answers the messages the packed screens send, after
content_shell's `content/shell/browser/shell_devtools_bindings.cc`. Read that file's changes
between the two versions, and run `tools/drive_first_app.py devtools`.

### Resources

Chromium leaves packing its resources to each embedder and keeps no list of what content and
Blink ask for; a string one asks for and can't find aborts the process that asks. So
`engine/paks.gni`, the one list desktop and Android pack, is everything content_shell packs
(its `repack("pak")` in `content/shell/BUILD.gn`), but content_shell's own pages and its test
resources. `tools/pak_check.py`, a step of the script and in `tools/test.sh mock`, fails when content_shell packs a file
the list doesn't: after a bump, add each new one with its target, or say in its `LEFT_OUT` why
not. Before it the list was copied by hand once, and 158's `<usermedia>` element's words were
never packed: Google's search page, which switches the element on for itself, crashed its
renderer on Android a second after it showed ("Unable to find resource: 47513", 2026-11-26).

### Our patches

None to Chromium's browser code. One setting of its own is changed from our code: twelve
connections to a site, not six, through `net::ClientSocketPoolManager`'s
`set_max_sockets_per_group_for_test` (`engine/common/main_delegate.cc`,
TwelveConnectionsPerSite; docs/daily-driver.md, "Queued"). A bump that renames it or
`HttpNetworkSession::SocketPoolType` stops the build there: find what sets
`g_max_sockets_per_group` now.

And one flag of Chromium's own is set for one target of its: `//extensions/common` is compiled
as desktop Android's, as its `command.cc` stops the compile on any other Android.
`tools/android-content-build.sh` adds `engine/android/desktop_extensions.h` to that target's
flags after gn. For the whole build, `is_desktop_android` changes content, Blink and WebUI too.
After a bump, `grep -rn IS_DESKTOP_ANDROID extensions/common` should still find `command.cc`
alone, outside tests. `extensions/renderer/bindings/api_binding_util.cc` has the same gap, but
only for an API with a property for some platforms alone: we ship none, and `privacy` is one,
which would end the page's process on a phone.

Two to a build tool, in `tools/chromium-patches`, which its `apply.sh` puts in before every
build, on the Mac and in container pb, because a fetch or a gclient sync puts Chromium's files
back. A patch that no longer applies stops the build, naming it; then
remake it against the new tree, or drop it if Chromium no longer needs it.

- `grit-files-not-pipes.patch` (from 160): grit hands each resource to zstd or brotli in a
  temporary file, not through a pipe. On this Mac, writing a pipe while reading another
  back stalls both ways at 0% CPU, about one run in three alone and every time under a
  build's load, with any Python and even with cat in zstd's place, so the first 160 build
  never got past its resources. Temporary files passed every run (docs/fragility.md, "The
  first Chromium 160 build sat still"). The two security agents this Mac runs may be why;
  that isn't shown.
- `rosetta/grit-no-threads.patch` (from 160), in container pb alone: grit compresses its
  resources one after another, not on eight threads. Under Rosetta those threads hang on a
  lock now and then, even with the files (docs/fragility.md, "A Linux build sat still on one
  grit step").

### What it does, for mac

Chromium is under the engine interface ([engine-interface.md](engine-interface.md)), so it
builds the engine and what is under it, and tests that interface; the core and the shells
above it don't change.

1. Writes `CHROMIUM_VERSION`, and its major in the README's diagram.
2. Fetches `chromium/src` at the tag in place (`tools/fetch-chromium.sh`), under the build
   lock: every checkout on this Mac builds on this tree, so other builds wait.
   With a remote build server answering, it puts the new clang there
   (`tools/remote/toolchain.sh`).
3. `web_features_bump.py`, then `pak_check.py`: exit 1 stops it; a person decides.
4. Builds (`tools/build.sh`), then `gen_hooks.py`. Generated files that differ in more than
   their version line, a method's line number in its header, or our own uses mean content's API
   moved: it stops and shows what changed. A compile
   error stops it with build.sh's known-failure hints. Otherwise it builds again with the new
   hooks.
5. Fetches the test tools for the version, ChromeDriver and the mock store's extensions
   (`tools/fetch-test-tools.sh`), then packs the app (`tools/package.sh`), which the test
   runs as people get it. Every other checkout's `.tools/` is still for the old version:
   `tools/fetch-test-tools.sh` there brings it to the tree's.
6. `tools/test.sh app`: the real engine through its driver and through ChromeDriver. It opens
   the app's windows on the desktop, so it asks first; a no stops there, and the same line
   again later runs it (the build is already done by then).

A patch within a major goes through with no hands after the yes. A new major stops at 3, 4 or
6 when it needs adapter work. After it: commit with `Notes: Chromium <version>, with its
security fixes`, and hand the branch to release, which runs the release run
([releasing.md](releasing.md)) and takes DuckDuckGo's field matching as at every release.

### Then android and linux

`tools/chromium-upgrade.sh android`, then `linux`, once the Mac's run has ended green: the web
features and the hooks are checked on the Mac's tree, and `CHROMIUM_VERSION` follows it. Both
build in container pb from one tree, `/work/chromium`, so `android` moves it
(`tools/android-content-fetch.sh`, under the container's build lock, with the pb-android VM
held up and lowered to nice 15) and `linux` syncs it again, which is quick. Each builds
(`tools/build.sh <platform> arm64`), and after asking, runs its driver: the APK on Android 17
(`tools/test.sh android`), the Linux app headless (`tools/linux/headless.sh`). Both need the
tester's slot. The container's builds stop when `/work/chromium` isn't at `CHROMIUM_VERSION`,
as the Mac's does.

Not in it, for now: worktrees, the macOS VM, watching for releases, notifications,
publishing.

### The first run: 155.0.8059.41 to 158.0.8127.89, 2026-11-24

Three majors at once, so it stopped where a new major should, and each stop that a later run
would meet again became a step of the script or a fix in the tool it called:

- chromium.googlesource.com answered 429 to the sync at 32 jobs: `fetch-chromium.sh` syncs 8
  at a time and tries again up to 3 times.
- A sync that failed had already checked out `src` at the new tag, so `chrome/VERSION` said
  done: the script fetches every time.
- The new clang wasn't on the remote build server, which runs on this Mac:
  `toolchain.sh` copies locally with `PB_RBE_SSH=local`, and the script runs it.
- 158's siso refused the remote compile of libc++'s clang module, whose depfile names the
  worker's clang folder: `build.sh` builds with `use_clang_modules = false`.
- The old `hooks_gen.h` was itself among what didn't compile: `gen_hooks.py` runs after a
  failed first build too, and the stop names what moved.
- The adapter moved by hand, in one commit with the version and the hooks: find in page
  (content numbers its own requests; the reply is the observer's `DidReceiveFindReply`),
  `ChildProcessId`, `CreateLoginDelegate`'s `do_not_prompt_for_login`, `EventArgs` for
  extension events, `GetBrowserContextLifetimeTracker` (none), and the window dispositions'
  new names.
- The test needs the mock store for the version and the packed app: the script fetches the
  one and packs the other.

`web_features_bump.py` on 158 found no missing interface and no gone name, and 17 new
delegate methods, which the web features session takes to him as rows.

Then Android and Linux, in container `pb`'s own tree, `/work/chromium`:

- Android: Kotlin's stdlib is `//third_party/android_deps:kotlin_stdlib_java`, and
  `ResourceBundle.setNoAvailableLocalePaks` is gone. On 158, EyeDropper and WebHID are there,
  both quiet, so the registry has them; `web_features_bump.py` compares the Mac's delegates
  only, so the Android drive found them.
- Android: Open on a downloaded text file showed ERR_BLOCKED_BY_CLIENT. Since 158, content
  refuses every content:// navigation unless the embedder's `IsContentSchemeURLNavigationAllowed`
  says yes; the engine answers as Chrome does. The method is Android-only, and both
  `gen_hooks.py` and `web_features_bump.py` compared the Mac's methods only, so neither saw
  it. Both now read the Android and Linux `#if`s too: `content-hooks.md` lists the methods
  only those have, and a new one changes it, which stops the script at step 4
  (`tools/platform_methods_test.py`, in `tools/test.sh mock`). I first called the drive's
  failure intermittent after one passing rerun; it failed 4 times in 4 afterwards. A drive
  failure on a new major is the version's until a look at the page shows otherwise.
- The container fetch's `gclient runhooks` hung for 8 hours, its python under Rosetta in a
  mutex: each try gets 30 minutes now, up to 3.
- Linux: `aura::Window::GetName` gives a `string_view`, and `gfx::ToRoundedSize` needs
  `size_conversions.h`. A page making a passkey killed the app: WebAuthn's Bluetooth check
  reached `BluezDBusManager::Get` before anything made it, and the engine now brings it up
  as content shell does.
- The headless Linux run's other failures weren't 158's but the driver's, met for the first
  time on Linux: Tab ran out inside the shell, which ends with the window's own buttons there;
  Cmd+[ and a Cmd-click are the Mac's; the Linux driver's menu read a submenu as off and
  didn't fill lists when choosing. The Mac-only checks it still runs there (osascript,
  launchctl, the Dock, deskrig) fail on Linux as before.

### The second run: 158.0.8127.89 to 160.0.8195.19, 2026-12-13

Two majors. Each stop became a step of the script, a fix in a tool it calls, or a line here:

- The first build stopped at build.sh's machine check (the shell's `node_modules` missing),
  after the tree had already moved: the script runs that check (`MACHINE_ONLY=1
  tools/build.sh`) before it asks, so a machine problem moves nothing.
- A gn error in the first build went on to `gen_hooks.py`, which then read content against
  half a build: the script stops when `build-first.log` says `RESULT=failed gn`. The error
  itself was the engine's protocol headers, which 160's gn wants through `public_deps`.
- The first Mac build sat still for six hours: 160's grit compresses resources through zstd and
  brotli pipes, and on this Mac a pipe written and read at once stalls both ways. `build.sh`
  puts in our one patch to a build tool (files, not pipes; "Our patches" above) and turns
  off grit's forking pool (`GRIT_DISABLE_MULTIPROCESSING=1`). The script's build watches
  siso's finished steps, not its log, which siso's heartbeat dots keep growing: 30 minutes
  with no finished step ends the build and stops the script. docs/fragility.md, "The first
  Chromium 160 build sat still for six hours".
- The adapter moved by hand: `EnumSet`'s `insert`/`contains` became `Put`/`Has`;
  `extensions.h` needs `content::WebContents` declared; the extension features are
  `extensions::GetProjectBAPIFeatures`. Five carried hooks went or changed
  (`content-hooks.md`), none used by hand code.
- The Mac app run caught a passkey change no compile would: since 160 content starts our
  discovery for every request, so a page asking for a security key was offered our Save. The
  engine declines by `make_credential_attachment`; my first fix used `available_transports`,
  which content empties of `kInternal` for us, and took Save away everywhere (run 2, 4 FAIL).
  docs/fragility.md, "Save offered to a page that wanted a security key, on 160".
- The gate's Android 10 drive found EyeDropper gone: since 160 Chromium leaves it out below
  Android 17 (API 37; `content/child/runtime_features.cc`), as it opens through an intent
  only 17 has. My run was on Android 17 alone. The registry says what a call gives below an
  API level (`android_before_37`, docs/web-features.md), and the drive passes its level.
- The first Linux build had four compiles end in a segmentation fault (exit 139), in four
  unrelated files and three toolchains, hours apart, with nothing printed and no clang crash
  report. The same build again finished with none. Unexplained; Rosetta is the likeliest.
  If it comes back, it goes in docs/fragility.md.

Watching a run in container pb: the Mac-side logs stay quiet while siso works there, so a
wait judges progress by the container's `out/<dir>/siso_localexec` (`docker exec pb stat`).
`tools/test.sh android` holds each emulator's output in
`build/android-drive-content/<unit>.log` until the end, so a wait on its own log sees nothing.

Results on 160.0.8195.19: Mac `tools/test.sh app` 747 ok, 0 FAIL; Android 17 482 checks,
0 failed; Linux headless 610 ok, 0 FAIL.

### The third run: 160.0.8195.19 to 160.0.8195.60, 2026-12-24

The first within a major, for its security fixes, on all three platforms at once. .60 was
Android's Stable and .45 the Mac's, both out on 2026-12-16; one version everywhere, so the newer.

- The Mac's fetch took 4 minutes and the container's 4. The grit patch applied, and the web
  features and the paks had nothing new. The first Mac build took 32 minutes, with no adapter
  work.
- The script still stopped at the hooks: `content-hooks.md` gives each method's line in its
  header, and patches above them had moved those lines. It ignored the version alone; now it
  ignores the line numbers and our own uses too (`hooks_moved` in the script). A method renamed
  or gone still stops it, tried with one of each.
- ChromeDriver had no .60 for the Mac, so `fetch-test-tools.sh` took 160.0.8195.19, the newest
  in Chrome for Testing's list. .45's file was there, but not yet in the list.
- The fetch and the source checks ran as a job of their own before the builds, as other
  sessions' mocks were running: a mock's paks check reads this tree, so it waits for one to be
  past that.
