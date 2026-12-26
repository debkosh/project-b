# Android

Can we build Android the same way as the Mac app? Mostly yes, and this page says what changes and why.
All Chromium paths below are in the 155.0.8059.41 tree (`chromium/src`).

## The short answer

- **Yes, on real content.** The same Go managers, the same `PBEngineCalls` table, the same C++ adapter files and
  the same web shell, transparent over the page, run on Chromium 155's content layer on Android. Tested on two
  emulators. Only the window and the start-up are new code.
- **It can't be built on macOS itself.** Chromium only builds Android on Linux x86-64. An amd64 container under
  Rosetta in a Colima VM on the Mac Studio does it: about 2.5 hours for the first build, and about 2 minutes after a
  change to our code.
- **The two binaries become three libraries.** Android has no `main` of ours. Content goes in one library that
  every process loads. Go goes in another that only the main window loads, so renderers, the GPU process and the
  app zygote never start Go. Checked on the emulator, in `/proc/<pid>/maps`.
- **The shell on `main` runs on it.** Tabs, favicons, the content hooks, the settings page with the frame colour
  and the theme, and the window manager's one layout, on `main` at 0.2.15. A phone runs the Mobile shell, made for it.
- **System WebView was tried first and dropped.** It ran the same managers and shell in a 2.5 MB APK, but it can't
  gate every request, and the shell shares a renderer with the page. What it showed is in
  [the alternatives](#6-the-alternatives-behind-the-same-engine-interface).

## 1. Can a content-based app be built for Android?

Yes. `content_shell_apk` is one, and it's small enough to copy from.

- The target is in `content/shell/android/BUILD.gn`: an `android_apk` with `shared_libraries` set to one library,
  and `content/public/android:content_java` for the Java side.
- Java starts everything. `ContentShellApplication` tells the browser process from a child by whether the process
  name has a colon. `ContentShellActivity` calls `LibraryLoader.ensureInitialized()`, then
  `BrowserStartupController.startBrowserProcessesAsync()`.
- The native side is two functions in `content/shell/android/shell_library_loader.cc`: `JNI_OnLoad`, and a hook
  that calls `content::SetContentMainDelegate`. `content/shell/app/shell_main_delegate.cc` creates a
  `BrowserMainRunner` and leaks it, because Android's looper is the message loop and content never shuts down there.
- A page gets on screen with `ContentView.createContentView()` and `webContents.setDelegates()`
  (`content/shell/android/java/.../Shell.java`), and a `ContentViewRenderView` that owns a `SurfaceView` and one
  compositor (`components/embedder_support/android/view/content_view_render_view.cc`).

The minimum Android version for a content build is 10 (API 29): `default_min_sdk_version` in
`build/config/android/config.gni`.

## 2. What host does it need?

**Linux on x86-64.** `docs/android_build_instructions.md` says "Building the Android client on Windows or Mac is
not supported and doesn't work", and `build/config/BUILDCONFIG.gn` asserts it:
`assert(host_os == "linux", "Android builds are only supported on Linux.")`. The comment above that assert calls
Mac-hosted Android "best-effort", but much of what `DEPS` pulls for Android is `linux-amd64` only, like the JDK
and `aosp_dalvik`.

Chromium's stated needs (`docs/android_build_instructions.md`): at least 100 GB of free disk, 8 GB of RAM, and
"more than 16GB is highly recommended".

The hosts we have, measured:

| Host | Fits? | What it took |
|---|---|---|
| The Mac Studio, as macOS | No | `gn gen` refuses: the assert above |
| The Mac Studio, an amd64 container in a Colima VM with Rosetta: 24 vCPU, 96 GB RAM, 230 GB disk | **Yes, used here** | Fetch, sync, build dependencies and hooks: 16 minutes. First build of `content_shell_apk`: 2 h 31 min, 47,280 steps. Then our APK: about 2 minutes. 57 GB used in the VM, 66 GB on the Mac's disk |
| A small cloud server: 4 vCPU (EPYC 7571), 15 GB RAM, 64 GB disk, 59 GB free | **No, by disk.** 15 GB must stay free, which leaves 44 GB against the 57 GB measured | Not tried. A rough estimate is 40 to 50 hours per full build: a single-threaded Python loop ran 3 times slower there than in the Rosetta container, and it has 6 times fewer cores |

**Recommendation: keep building in the Mac VM.** It's the fastest machine we have, even through Rosetta: the same
Python loop took 3.1 s in the container against 2.2 s natively on the Mac. Growing the cloud server's disk to 128 GB would
make the checkout fit, but at about two days per full build it isn't worth it, and it would load a box that serves
the portal and the RBI fleet. A native Linux x86-64 machine with many cores would beat both, but we don't have one.

Three traps, all from Rosetta:

- **Go tools hang.** `cipd` sat for 20 minutes with every thread in a kernel futex wait. Go's async preemption
  signal and Rosetta's own lock deadlock. `GODEBUG=asyncpreemptoff=1` fixes it, for `cipd` and for `siso`, which is
  Go too. Both scripts set it.
- **About 1 compile in 15,000 dies** with `exit=-1` and no message (3 of 47,280). Run again, they pass. The build
  script retries once.
- **Rosetta's future.** Apple has said full Rosetta ends after macOS 27. Reports say a subset stays for Linux VMs
  ([OSnews](https://www.osnews.com/story/145279/macos-27-drops-intel-support-will-be-last-release-with-rosetta-2/),
  [Apple developer forums](https://developer.apple.com/forums/thread/787530)). That's not confirmed from Apple's
  own documentation, so check it before macOS 28.

## 3. How do Android's processes change the two-binary model?

On Mac, content's `GetChildProcessPath` names a program, and that program is the helper with no Go in it. Android
has no programs to choose between.

- **Every process comes from a zygote and starts in Java.** `ActivityThread` runs first, in every process, and
  our native code only arrives when Java loads it. There is no `main` to link Go into.
- **Children are Android services.** `content/browser/child_process_launcher_helper_android.cc` calls Java's
  `ChildProcessLauncherHelperImpl`, which binds a service declared in the manifest:
  `SandboxedProcessService0..N` for renderers with `android:isolatedProcess="true"`, and `PrivilegedProcessService`
  for GPU and network (`content/shell/android/shell_apk/AndroidManifest.xml.jinja2`). They're the same APK
  and the same libraries, only a different process name.
- **Renderers can fork from an app zygote.** `android:useAppZygote="true"` with `ZygotePreload` loads the content
  library once, then forks. Its own comment in `content/public/android/.../ZygotePreload.java` says code there
  "should not create any thread". Go's runtime creates threads when it loads, so Go must never be preloaded there.
- **The library list is explicit.** `LibraryLoader` loads what `NativeLibraries.LIBRARIES` names, in every process
  (`ContentChildProcessServiceDelegate`). What isn't on that list never loads in a child.

So the same idea survives in a different shape:

| | Mac | Android |
|---|---|---|
| Content and the adapter | `libproject_b_content.dylib`, linked at load time by both binaries | `libproject_b_content.so`, on `LibraryLoader`'s list, in every process |
| Go | Static in `project_b`, the main binary | `libcore.so`, not on the list |
| What keeps Go out of children | They run a different binary | They never load that library |
| How the two meet | `main` calls `PBInit`, then hands the table to `ProjectBMain` | Java calls `GoCore.init` before content starts, then passes the table's address across, as a `long` |

**Library loading.** The owner dislikes `dlopen`, and on Android it can't be avoided: `System.loadLibrary` is the
only way native code gets into a process that started in Java, and Chromium's own `LibraryLoader` does the same
through `android_dlopen_ext` (`docs/android_native_libraries.md`). What we keep is the part that matters: one
explicit load in one place, and `DT_NEEDED` for anything below it. The library still has no link-time reference
to Go, because the table crosses at runtime, as it does on Mac.

## 4. How does Go fit so renderers never start it?

Go's runtime starts by itself when the library holding it loads, so the rule is the same as on Mac: the only thing
that may load `libcore.so` is code that runs only in the main process. That code is `BrowserActivity`, because an
activity with no `android:process` only ever runs in the main process. A child process runs only its service and
`BrowserApplication`, and neither touches Go.

How it's laid out (`engine/android/BUILD.gn`):

| Library | What's in it | Who loads it |
|---|---|---|
| `libproject_b_content.so` | Content, Blink, V8, the network stack and the C++ adapter | Every process, through `LibraryLoader`: it's the APK's `shared_libraries` |
| `libcore.so` | The Go core, built by `engine/build_go.py` with Chromium's own clang | Nobody directly |
| `libproject_b_go.so` | One C function, `GoCore.table()`, that returns Go's `PBGoCalls`. Links `libcore.so` | `GoCore`, from `BrowserActivity` |

`libcore.so` and `libproject_b_go.so` are `loadable_modules`, so they're in the APK but on nobody's list. Java hands
the table's address to the content library as a `long`, and `SetGo` takes it from there, the same table `app/main.cc`
fills on the Mac. Neither content library depends on the Go ones (`llvm-readelf -d`).

**Checked on the emulator:** `/proc/<pid>/maps` shows `libcore.so` mapped in the main process,
and in none of the two renderers, the GPU process or the app zygote.

Things that are different on Android:

- Every Go engine call lands on Android's main thread, which is content's UI thread, as on the Mac, and
  `post_wakeup` posts to it as before.
- `onDestroy` ends the process. Go's state can't outlive the views it describes, and a new window in the same
  process would otherwise find managers describing a page that no longer exists.
- Stderr is `/dev/null` on Android, so the timeline, which is all the app logs ([logging.md](logging.md)), prints
  to the system's log instead: `adb logcat -s ProjectB`. Its file is `timeline.log` in the profile, as on the Mac.

## 5. Does the transparent shell over the page work on Android?

**Yes, tested.** Touches need nothing new. Android offers a finger down to views from the top, and the one that
accepts it keeps the whole gesture, so the shell's view refuses when the point is outside the shell's rectangles and
the page gets it. That's the same question as the Mac's `hitTest:`.

Two details:

- `setMotionEventSplittingEnabled(false)` on the parent, or a second finger landing on the bar during a pinch would
  go to the shell.
- `navigator.maxTouchPoints` marks a phone, not `pointer: coarse`. Chromium calls any device with a stylus a fine
  pointer (`ui/android/java/.../TouchDevice.java`), and the emulator's touch screen says it has one, as an S Pen
  phone would.

**With one compositor for both, not two views.** `ContentViewRenderView` owns one
`SurfaceView` and shows one `WebContents`, and two stacked `SurfaceView`s won't blend: Android draws each as its own
hardware layer. So the window (`engine/android/window_android.cc`, `BrowserWindow.java`) is:

    FrameLayout
      SurfaceView      one compositor. Root layer -> shown page's layer, then shell's layer on top
      ContentView      one per tab, at the page's rectangle. Only the shown tab's is visible. Draws
                       nothing, takes touches and the keyboard
      ShellHolder      full window, refuses a finger down where the layout says page
        ContentView    shell. Draws nothing

Why it works, from the source:

- `components/thin_webview/internal/compositor_view_impl.cc` already builds a compositor over its own root layer
  with `web_contents->GetNativeView()->GetLayer()` as a child, so the layers aren't tied to one view.
- `ui/android/delegated_frame_host_android.cc` creates each `WebContents`' surface layer with
  `SetContentsOpaque(false)`, so a transparent shell can blend over the layer below.
- `ContentView.onTouchEvent` forwards through `EventForwarder` to its own `WebContents`, so the same
  `dispatchTouchEvent` refusal routes touches.

Only the shown tab's layer is in the compositor's tree, so a hidden tab costs no drawing; content is told it's
hidden, as on the Mac. The root layer is the frame colour, so it shows before the shell's first frame and under a
crashed page.

On the emulator: the bar and the suggestions draw over the page, a tap or a swipe just below the bar reaches the
page, the keyboard types into whichever was touched, and the page follows a rotation. The page's position uses the
same stale-size rule as the Mac, and each move sets both the layer's position and the view's margins.

## 6. The alternatives behind the same engine interface

| | System WebView | GeckoView | Our own content |
|---|---|---|---|
| Size of the APK | 2.5 MB | 91.5 MB AAR for arm64 alone, [version 159](https://maven.mozilla.org/maven2/org/mozilla/geckoview/geckoview-arm64-v8a/) | 122 MB, from a 199 MB unstripped, non-official library. An official build would be smaller; not measured |
| Engine version | Whatever the phone has: 113 on the Android 14 image, 133 on the Android 16 image | Ours, shipped with the app | Ours, pinned to the desktop build |
| Same engine as desktop | Blink, but not our version | No. Gecko on phones and Blink on desktop means testing every site twice | Yes |
| Renderers | One, for all views. `GetMaxRendererProcessCountOverride` returns 1 and `ShouldDisableSiteIsolation` returns true (`android_webview/browser/aw_content_browser_client.cc`) | Its own multi-process | Separate shell and page, with site isolation |
| A page spinning | Freezes the shell too. Tested | Separate, if the shell isn't Gecko | The shell keeps working. Tested |
| Network stack | Theirs. No hook below the request level | Theirs (Necko) | Ours, including certificates, proxy and DNS |

**URL policy on every request is what decides it.**

| Request | WebView | GeckoView | Content |
|---|---|---|---|
| Top-level GET a page starts | `shouldOverrideUrlLoading` | `NavigationDelegate.onLoadRequest` | `NavigationThrottle` |
| Top-level the app starts (`loadUrl`) | Not offered: "[this is not called for navigations which the app initiated](https://developer.android.com/reference/android/webkit/WebViewClient#shouldOverrideUrlLoading(android.webkit.WebView,%20android.webkit.WebResourceRequest))". We ask the managers first ourselves | Yes | `NavigationThrottle` |
| Back and forward | Not offered. We ask before moving | Not checked here | `NavigationThrottle` |
| Redirect | Offered, GET only | Not checked here | `NavigationThrottle` |
| Top-level POST | **Not offered**, in `AwContentBrowserClient::ShouldOverrideUrlLoading` ("Only GETs can be overridden"). Tested: a form reached the network past the gate | Not checked here | `NavigationThrottle`. Tested: the same form is blocked |
| Iframes and subresources | `shouldInterceptRequest`, on a background thread, and it can only answer with a substitute response. Doesn't see the POST body | Through a built-in WebExtension's [`webRequest`](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/webRequest/onBeforeRequest), which can cancel | `URLLoaderThrottle` and `WillCreateURLLoaderFactory` |
| WebSocket, WebTransport, WebRTC | **No hook.** `shouldInterceptRequest` isn't called for these | Not checked here | `CreateWebSocket` and friends on `ContentBrowserClient` |
| Service worker fetches | A separate `ServiceWorkerController` client | Not checked here | Same path as other requests |
| Downloads | `DownloadListener`, after the fact | `onExternalResponse` | Our `DownloadManagerDelegate` |
| Proxy or SWG steering | [`ProxyController`](https://developer.android.com/reference/androidx/webkit/ProxyController), one setting for all WebViews in the app | Runtime and extension proxy settings | Per-context `NetworkContext` |

Other things content gives us that WebView can't: the same native code as the desktop build, so a feature only
gets written once; client certificates and device trust below the WebView API; session and cookie control; the
extension system if we ever want it; and no `; wv` in the user agent. Google's sign-in refuses embedded WebViews.

**Recommendation: our own content on Android, on the same interface as the Mac.** It's built and it works. WebView was
built first, as a stopgap, and dropped: the holes above are in the platform and we can't close them. GeckoView would close most of them, but puts a second engine
under every site we support.

## 7. How an existing Chromium-based browser does it

That browser is a different animal: it builds Chromium's whole `chrome` layer for Android, `chrome_public_apk` or
`chrome_public_bundle`, with its overlay on top (`src/scripts/utils/build_utils.py`), and its Android code is
Java inside `org.chromium.chrome.browser` (`docs/android/Guide.md`). It runs on Chromium's own Android host rule,
so the same Linux requirement applies, and `target_devices = arm64 x86` in `src/scripts/config/config.ini` picks the CPU.
Project B has none of that layer, so nothing there is reusable except the signing and the knowledge that the
pinned version builds.

## The content build

| Folder or file | What it is |
|---|---|
| `engine/android/BUILD.gn` | The APK: the content library, the Go libraries (`libcore.so` holds the shell's pages) and the pak as an asset. The engine's sources it shares with the Mac and Linux come from `engine/sources.gni`, the one list both BUILD.gn files read; only the `*_android` files are its own |
| `engine/android/window_android.cc` | `Window` on Android: one compositor, the shell's layer over the shown page's |
| `engine/android/java/.../BrowserWindow.java` | The views: the surface, a `ContentView` per tab and the shell's, the touch rule, the frame colour |
| `engine/android/java/.../BrowserActivity.java` | Starts content, then the window, then Go |
| `engine/android/java/.../BrowserApplication.java` | Runs first in every process, as content needs |
| `engine/android/java/.../GoCore.java`, `go_table.c` | The one load of Go, and its table |
| `engine/android/library_loader.cc` | `JNI_OnLoad` for every process |
| `engine/build_go.py` | `core/` as `libcore.so` (the Mac's `libcore.a` too), with Chromium's clang and the NDK's sysroot, holding the phone's part of `shell/dist` (`core/shellfiles`) |
| `tools/android-content-fetch.sh` | Chromium for Android, at the tag in `CHROMIUM_VERSION` (`TAG=$(cat CHROMIUM_VERSION)`), and its Linux build dependencies, once |
| `tools/android-content-build.sh` | Our patches to Chromium's build tool (`tools/chromium-patches`), `gn gen` and the build, inside the container |
| `tools/build.sh android arm64` | Builds the shell, copies a checkout's tracked files and the built shell into the container, builds there, and copies the APK out to `build/android/content-unsigned.apk` with the commit it was built from; stops the VM. One run at a time on the Mac (a lock on the Mac for the whole run); it holds `/work/.vm-in-use.lock` shared from starting the container to its end, and leaves the VM up while the container's build lock or that lock is held by anyone else, such as a Linux build, which holds it shared too. A build holding no lock while it started and copied its tree in had the VM stopped under it by another build's end (2026-11-20). `tools/build.sh linux arm64` takes the container's build lock too, so Linux and APK builds take turns: an APK build may wait for a Linux build to finish. Two at once ran the VM out of memory on 2026-11-20. Starting the VM, starting the container and taking that hold are one step, and letting go of the hold and stopping an idle VM another, each under a lock on the Mac (`tools/colima-vm.sh up|down <hold>`, which tools/linux/headless.sh uses too): two `colima start`s of the profile at once failed at its vsock and boot scripts on 2026-11-22 |
| `tools/package.sh android` | Compresses that APK's libraries and signs it on the Mac, into `build/android/project-b-content.apk`, once it has checked the APK was built from HEAD |

The rest of the adapter is shared with the Mac: `engine/browser/` and `engine/common/`, with `BUILDFLAG` guards. The
ones that change behaviour on Android: the pak comes from the APK and goes to each child as an open file, the shell's
files come from Go, as on the Mac, pages are handed over as `WebContents` rather than native views, `RunProcess`
starts the browser and returns, because Android's looper is the message loop, and the shell's delegate opens
Android's colour picker.

To build, in your own checkout, with container pb from the tester:

    tools/build.sh android arm64                  # build/android/content-unsigned.apk
    tools/package.sh android                      # build/android/project-b-content.apk, signed

The build copies the tree it's given (`REPO`, `/repo` by default) into `/work/tree` in the container, rewriting a
file only when its content changes, and GN builds that copy. A release builds another checkout than the one the
container mounts, and ninja goes by file times, so building either one in place could keep a stale output.

The VM and container were made with `colima start -p pb-android --vz-rosetta --arch aarch64 --cpu 24 --memory 96
--disk 230` and `docker run -d --name pb --platform linux/amd64 -v pb-work:/work -v <this worktree>:/repo ubuntu:24.04
sleep infinity`; the checkout lives in the `pb-work` volume.

Minimum Android 10 (API 29), arm64 only. Libraries are compressed in the APK to halve the download, so Android
unpacks them at install, which costs about 200 MB of phone storage. The version is `VERSION`'s, for the APK's
`versionName` and for Go's updater, and the `versionCode` grows with it: 0.2.13 is 2013.

### What was tested

`tools/drive_android.py`, on an Android 14 emulator and an Android 16 emulator with 16 KB memory pages, both
headless. Before tabs, 29 checks passed on both. The driver presses the Mobile shell's controls, its menu
sheet and its switcher, and checks its own: the back key on each sheet, the long-press link menu and the group
strip, with a screenshot of each screen in light and dark. See [The shell on a phone](#the-shell-on-a-phone). `tools/test.sh android` runs it on each emulator in turn, Android 10, 14, 16 with 16 KB pages and 17 (the amarit units `project-b-emu-29`, `project-b-emu`, `project-b-emu-16k`, `project-b-emu-37`), starting any that isn't running and stopping it after. Results and screenshots land in `build/android-drive-content/<unit>`.

- Typing a URL, a tap on a link, back, forward, reload, the phone's back key.
- Suggestions from history, over the page, with the keyboard up. A tap on one loads it.
- History surviving a force stop. An emoji in a title reaching Go intact.
- A link from another app (an http or https `VIEW` intent) opening as a new tab, with the app running and from a
  cold start. The activity hands it to Go's handover, the one a second copy uses on the Mac, once Go has started.
- A tap and a swipe just below the bar going to the page. Typing into a form in the page. Holding a finger on text.
  A tap in landscape.
- A blocked host, typed, through a redirect, and as a form POST. A failed load staying out of history.
- Go in the main process only: not in either renderer, the GPU process or the app zygote.
- Separate renderers for the shell and the page. A page in an endless loop while the bar takes typing.
- The page's renderer killed in front: the bar says Crashed, and reload recovers. Killed with the app in the
  background, as Android ends one for memory: no crash; back in front, the page loads again by itself, where it was
  scrolled and with its form, as Chrome's does. The shell's renderer killed: it comes back
  and works. The GPU process killed: the app keeps working. The window then takes a new surface, as Chrome's
  `CompositorView` does: the next GPU process never drew to the dead one's, and the window kept its last frame.
- Real sites over the office network: `example.com`, Wikipedia.

Measured on the Android 16 emulator, before tabs, both builds showing `example.com`, one run each:

| | Content | WebView |
|---|---|---|
| Window on screen, `am start -W`, cold then warm | 1.05 s, then 0.46 to 0.48 s | 0.48 s, then 0.24 to 0.25 s |
| Main process RSS, threads | 244 MB, 50 | 211 MB, 60 |
| GPU process | 195 MB | Inside WebView's own processes |
| Renderers | Two, 190 MB each | One, 228 MB, owned by the WebView package |
| App zygote | 98 MB | Shared `webview_zygote`, 59 MB |

The window being on screen isn't the shell being painted, which wasn't measured. The content build is non-official,
with DCHECKs off, so an official build should be a little faster and smaller.

Content-only things not tested: a real phone and its GPU, battery, video, file upload, downloads, permission
prompts (none are wired), `target=_blank`, and Android 10 to 13. Hover and mouse wheel aren't routed by the hit
test, only touches.

One driver trap: Android takes the app zygote down a few seconds after a force stop. A start inside that window
reused the dying zygote once and hung until it was killed, after which no renderer would start. The driver waits for
it to go. A user won't force-stop and relaunch inside a few seconds, but it's worth knowing.

Two more for whoever writes a part: an ElementTree node with no children counts as false, so
`find(...) or find(...)` drops a real match (a `<button>`'s node has none); test against `None`.
And the Mobile shell's tab count isn't in the accessibility tree, where the Tabs button is only
its label: count the switcher's "Close …" buttons instead.

### Android 17's renderers

From Android 17 (API 37) content starts renderers with no Java in them, as native services, so the app needs two
things the older releases don't, both copied from content shell. Without either, the app closed on open on a
Galaxy A55 on Android 17 (0.2.56), and 0.2.57 fixed it.

- **The services.** `AndroidManifest.xml.jinja2` declares `NativeOnlySandboxedProcessService0` and `1`, one on the
  app zygote and one off it, which name `libproject_b_content.so` and `NativeChildProcessService_onCreate`.
  Without them the first renderer's launch throws in the main process.
- **The start hook.** `library_loader.cc` defines `NativeInitializationHook` as a global function. A renderer
  with no Java has no `JNI_OnLoad`, so `content/app/android/javaless_child_process_service.cc` calls the hook by
  name, and a weak default that returns false stands in when the library has none: the renderer then stops at
  "Failed to initialize native" and every page shows as crashed.

Checked on an Android 17 emulator (opens, loads `example.com`) and on an Android 10 one (opens).

## Signing

The APK is signed with `android.keystore` in the key folder (`tools/keys.sh`: `$KEYKOSH_ROOT/project-b`, else
`.keys/`), made once by `tools/android-signing-setup.sh`, password in `~/PW_TOOLS/lab-secrets.env` as `PROJECT_B_ANDROID_KEYSTORE_PASSWORD`. Losing the key forces every phone to
uninstall before it can update.

## The shell on a phone

This is `main` at 0.2.15. Everything the Mac app's shell does goes through the same managers and the same
adapter here, with `Window` as the one Android file (`engine/android/window_android.cc`).

| On `main` | On Android |
|---|---|
| Tabs: create, show, close, favicons, a page opening a tab | The same managers. Each tab has its own `ContentView`; the window's layout says which page layer the compositor draws: the first tab it lists. The shell shows them differently: see below |
| Content's hooks, carried to Go by the generated classes | The same classes. Eight hooks content only declares off Android (five for window controls from the web, three others) are left out by the same platform condition content uses: `tools/gen_hooks.py` copies it into `hooks_gen.h` and `hooks_gen.cc` |
| Settings at `chrome://settings/`, in a tab of ours | The same tab: a `PageTab` in our pages' context, with its `ContentView` and its page layer as any tab has. General only, without the tab layout, and no Keyboard section, since a phone has no shortcuts. The custom colour opens Android's own colour picker, because Blink on Android has none inside the page; every tab's delegate answers `OpenColorChooser` with the one Chromium's embedders share (`components/embedder_support/android/delegate`). The phone's back key is no different there: back in its history, or out of the app |
| The theme: System, Light or Dark | The pages follow it as on the Mac. The window's own parts, the title bar on a Mac, are the navigation bar here: white, or the dark theme's near-black, or the toolbar's colour while the scene is behind that ([wallpapers.md](wallpapers.md#behind-the-bars)), and as the system is, the phone's dark mode decides. The status bar stays the frame colour |
| Menus and keyboard shortcuts (`core/commands`) | Desktop only. A phone has no menu bar, so `set_menu` and `app_command` do nothing, and the shell's buttons run their commands as on the Mac. A phone's keyboard was not tried |
| Crash logs | Go's `crash.log` and the child process observer's `crashes.log` in the profile, as on the Mac, and the shell's notice after a crash; only after one Android's exit reason calls a crash, a native crash or not responding, or, where Android keeps no reason (before 11, or after the phone lost its power), one its crash log holds; not after Android ended the app for memory, a swipe-away or a Force stop ([first-app.md](first-app.md#crashes)). The notice's Details opens the report in a tab of ours, the Report page, to read first, with Copy, Save report and Share ([crash-and-error-reports.md](crash-and-error-reports.md)). The report holds the release, Android's version, the device, those logs, the timelines' ends, the end of the app's own logcat, and apart from it the app's last crashes that Android kept, which go back days, each dated, and from Android 11 Android's record of how the app's process and the GPU process ended; a renderer's crash Android files under the renderer's own isolated user id, out of the app's reach; the newest three of this run's crashed children's own lines, found by the pids content gave of each end, which hold a renderer's abort message and stack once the app may read every app's log: `adb shell pm grant dev.projectb.browser android.permission.READ_LOGS`, which the manifest asks for and only adb grants, as on a phone we develop on; with it the app's own sections still keep the app's lines alone; the newest failed loads; and crashpad's newest crash dumps, read as text. Every line is whole, addresses included: the person chooses whom to send it to. Each part is capped at its newest lines and nothing is deleted. Share hands the text to Android's chooser; Save report writes it to `profile/reports` and keeps it as a finished download, since the chooser may offer nowhere to save a file: in the Downloads list, copied into the shared Downloads through MediaStore as downloads go, with the notification of a finished download, whose tap opens it. Nothing leaves the phone unless the user sends it |
| The frame colour | Our grey for light or dark, or an installed app's colour: paints the root layer, the window's background and the status bar |
| The window manager's one layout | `SetWindowLayout` places every tab's view and gives `BrowserWindow.java` the regions; the first region holding a finger decides |
| `WindowState` | The window's size in CSS pixels, no buttons, square corners, and `full_screen` true |
| Pictures of the pages | The Mobile shell's switcher shows each tab's page as it last looked (`thumb`). Go asks the engine to copy the page as a tab is left and as the switcher opens (`captureTab`); the engine copies it from the compositor, 720 pixels wide at most, keeps a JPEG per tab and serves it to the shell at `chrome://thumb/<tab>`. The copy completes though the tab is hidden just after: the window's one compositor keeps the page's surface until it is done. The Mac makes them only for a phone shell named outright |
| Updates | The same manager and the same `amarit.Client`, every minute, on the `android/arm64` asset. The APK is downloaded into the profile, size and sha256 checked by amarit, and the bubble and the settings panel offer to install it: see [Updates on a phone](#updates-on-a-phone) |

**The Mobile shell.** A narrow window, a phone's, loads the profile's `phoneShell`, one the registry marks
`phone`, `mwshell` until another is chosen; a wide one, a tablet's or an opened foldable's, loads Standard
([large-screens.md](large-screens.md)). The APK carries those two web shells and the settings page
([shells.md](shells.md#the-mobile-shell)). Mobile is: one
bar at the foot, a tab switcher, tab groups in a strip, the long-press link menu the shell draws, and the bars
hiding on scroll. The phone's back key closes the shell's sheet or ends its address editing first
(`set_shell_back`), then settings', then goes back in the page, then on a tab with no history closes it, the
tab used before it taking its place (`Window::BackKey` sends `closeTab` with `then: "recent"`), down to the last tab,
whose closing closes the window, and so the app, as any way of closing the last tab does ([windows.md](windows.md#every-window-has-a-tab-decided-2026-11-18)). Settings, Look has Address bar, Top
or Bottom.

### Updates on a phone

`core/update` does on the phone what it does on the Mac, up to the download: the same check every minute, the
same switch, the same Check for updates, against the same `releases.json`, for the `android/arm64` asset. What
changes is what happens to the download (`Config.Install`, set in `core/cmd/lib/update_android.go`):

- The APK is staged as it was downloaded, in `profile/updates/stage`. There is no bundle to unpack or version to
  read from it, and no writable-location check.
- The bubble says "Install to update", the settings page says the release is ready to install, and its button
  becomes Install update. Either one hands the APK to Android's package installer: Go calls the engine's
  `install_update`, and `BrowserWindow.installPackage` opens it with `ACTION_VIEW` through a `FileProvider` that may
  read that one folder (`res/xml/updates.xml`). The app declares `REQUEST_INSTALL_PACKAGES`.
- Android does the rest. The first time, it asks the user to let Project B install apps; then it shows its own
  install dialog, refuses an APK signed with another key, and replaces the app once the user agrees. Nothing is
  installed silently. A user who cancels can tap again: the release stays staged until the next start.
- Trust is the signature: the phone only accepts an update signed with the key the installed app has.

The real app always checks the published manifest. It was checked once on the emulator against a local manifest
through a launch extra that has since been removed: 0.2.13 found 0.2.14, offered it, and Android's installer
replaced it.

What doesn't apply on a phone, and what the app does instead:

- **Dragging the window.** It fills the screen and never moves, which is what full screen means to the window manager,
  so it sends no drag areas.
- **Window buttons.** There are none, so the shell leaves its 8px ends. Minimise, which nothing on a phone sends, moves
  the app to the background; zoom and full screen do nothing, because the window already fills the screen. Close
  finishes the activity, which ends the process.
- **The frame's band.** The shell's own edge strips draw it. With square corners there is no curve for the window to
  draw over the page, so `frame_width` isn't used.
- **The window title.** A phone doesn't show one.
- **DevTools and the driver.** The remote debugging endpoint and its window commands, and `driver.mm`, stay on the Mac.
- **Menus and keyboard shortcuts.** Desktop only: see the table above.

Open:

- **The colour before Go starts.** The window shows the light grey from `styles.xml` until Go's first
  layout, so a phone in dark sees it for about a second at a cold start.

`tools/drive_android.py` checks this shell too: New Tab in the menu, the switcher switching tabs, and settings
opening, along with everything under
[What was tested](#what-was-tested). It holds no positions. Content fills Android's accessibility tree with the
shell's controls by their labels, the settings page and the shown page, each with its place on the screen, and the
driver reads that tree (`uiautomator dump`) to find what to touch and to wait for what a touch caused. A change to
the shell's layout needs no new numbers; a control that loses its label does.

    amarit start project-b-emu          # the emulator: AVD project-b-test, adb serial emulator-5600
    # Also stopped and ready: project-b-emu-29 (Android 10, emulator-5604), project-b-emu-16k
    # (Android 16, 16 KB pages, emulator-5602) and project-b-emu-37 (Android 17, emulator-5606).
    tools/test.sh android               # PB_APK picks another APK than build/android/project-b-content.apk
    amarit stop project-b-emu

The emulators share one netsimd, which carries their Wi-Fi, and each exits when it goes. It runs as its own unit,
`project-b-netsim` (`netsimd -i 2 --no-shutdown --grpc-port 8877`), and every emulator unit connects to it with
`-packet-streamer-endpoint localhost:8877`. A unit made without that flag spawns its own netsimd in its process
group, and amarit stops a unit by killing the whole group: stopping or restarting that one emulator then takes
every other one down with it, each log ending in `Netsim Wifi ... is gone ... GOAWAY`. Instance 1 is netsim's
default, which an emulator started without the flag may hold, hence 2. Make or remake an emulator unit with the
same flags, for example:

    amarit run -name project-b-emu-16k -restart never -dir ~/PW_TOOLS/project-b-android-work \
      ~/Library/Android/sdk/emulator/emulator -avd project-b-test-16k -port 5602 -no-window -no-audio \
      -no-boot-anim -no-snapshot-save -gpu swiftshader_indirect -packet-streamer-endpoint localhost:8877

To remake a running one, `amarit rm` it and `amarit run` it again, then `amarit restart` it: `run` adopts the
emulator still running with the old flags rather than starting it again.

After an emulator dies mid-run, the installed app can fail every launch with SIGBUS in `libproject_b_content.so`;
uninstalling it and installing again clears it.
