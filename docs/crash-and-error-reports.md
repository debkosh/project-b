# Crash and error reports

When a page crashes or fails to load, the app can say exactly why: the crash's own stack
and message, or the network's own account of the failed load. It is all kept on the
device, and goes no further unless the person shares or saves the report.

## What a person sees

- **A failed load's or a crashed page's notice** keeps its sentence and its error line
  ("ERR_QUIC_PROTOCOL_ERROR") and gains **Details**, a quiet button after Try again or
  Reload and Go back: one of Go's notice actions (`details`), so every shell that draws
  Go's actions has it.
- **The last run's crash notice** offers **Details** and **Dismiss**: Details replaces
  Share report and Save report, which move to the Report page, so the person reads the
  report before choosing what to do with it (ux, 2026-12-01).
- **Details opens the Report page,** a page of ours in a tab beside the one it is about,
  titled by what it is about: "Report: Can't reach example.com", "Report: page crashed",
  "Crash report". One line says it is everything the report holds and that nothing has
  been sent; then **Copy**, **Save report** and, where the system has a share sheet (the
  phone and the Mac), **Share**; then the report, monospace, wrapping. On a phone its bar
  has ←, which leaves it as the back key does. A window has one Report tab, showing the
  report last asked for.
- **A failed download has Report:** on a phone a row in its ⋮ sheet, before Remove from
  list, with its own icon (a speech bubble with "!", for Report only); elsewhere a Failed
  line in its Details, why in words, then a quiet Report button. It opens the Report page,
  "Report: Couldn't download <name>": the download, its address, the page it came from, why
  it failed, the platform, and the ends of this run's and the last run's timelines, where a
  fetch that failed says its network error. The download bar keeps only Retry. Before, a
  failed download offered no report, and only a crash's carried the timeline, so a phone
  could not say why a stream failed (2026-12-10).
- **A crash's report** holds everything the crash report held before, and now also the
  newest failed loads and crashpad's newest crash dumps, read as text.

## Crashes: Chromium's crash reporter

The app runs crashpad, Chromium's crash reporter, set up as content_shell sets it up:
`ShellCrashReporterClient` and `InitializeCrashpad` in the main delegate, the handler
packed with the app (`chrome_crashpad_handler` on the Mac and Linux, and
`libchrome_crashpad_handler.so` in the APK), and on Android and Linux the crash signal's
descriptor handed to each child process, as `GetAdditionalMappedFilesForChildProcess` does.
This follows the rule for resource paks: what content_shell does, we do, on each Chromium
bump.

- **Every process.** The browser, renderers, the GPU process and utilities each write a
  minidump when they crash.
- **Nothing is uploaded.** Uploads are off in the client and there is no upload address.
- **Where.** The profile's `crashes/` folder, crashpad's own database. The app keeps the
  newest ten dumps and deletes the rest at start-up, after the shared start-up wait.
- **Go's own faults stay Go's.** The Go core installs signal handlers too, and Go uses a
  bad memory access in its own code to raise a panic that can be recovered. On Android and
  Linux the app gives crashpad a first-chance handler that hands any fault inside the Go
  library's code to Go's handler; crashpad takes everything else. On the Mac, crashpad
  listens for Mach exceptions only after signals were left unhandled, so Go is untouched.
  A test makes a recovered Go panic and a C++ crash in the browser process, and checks
  that the first leaves no dump and the second leaves one.

### What a crash's part of the report says

The engine reads each dump with crashpad's own minidump reader and turns it into text:

- the process type, the time, and the signal or exception;
- **the message**: Chromium keeps a failed CHECK's file, line and words in the
  `LOG_FATAL` crash key, so "Check failed: ... Unable to find resource: 47513" shows as is;
- the crashing thread's frames, each as module, offset and the module's build id;
- the other crash keys Chromium sets, such as the renderer's site.

Frames name modules and offsets, not functions: the libraries we ship are stripped, and
Chromium's symbols run to gigabytes. The frames are walked by frame pointers, which
Chromium keeps on arm64 and x86-64, so a frame a function without one skipped is missing.
`tools/symbolize.py <report> <build folders>` turns a report's frames into function, file
and line from that build's own unstripped libraries (an Android build's `lib.unstripped`,
the Mac's or Linux's out folder), and says so when a library is another build than the
frame's. An APK build takes the unstripped copies of the APK's libraries out of the
container with the APK, into `build/android/lib.unstripped`, since the next build there
replaces them, and `tools/release.sh` keeps a published APK's by version, under
`~/PW_TOOLS/project-b-release/<version>/symbols`. It keeps a published Mac build's there too,
in `mac-arm64`: the unstripped copies the official build leaves in `out/rel`, about 320 MB a
version, every Stable's and the newest five Devs'. They name functions, not lines: the
release build has no debug information (`symbol_level = 0`). On most crashes the
message alone names the cause, but not in an official build: there Chromium's CHECK
crashes at once and writes no message (base/check.h), to keep the code small, so a
published Mac build's report has the process, the exception and the frames, and no
Message line. The Android and Linux builds that ship are not official, and keep it.

## A run that was killed is no crash

"Project B crashed last time" comes at a start that finds the last run's crash.log, which
a clean quit deletes. A run that was killed leaves it too: a Force Quit, a shutdown that
didn't wait, the power lost. Android says why a process ended (docs/fragility.md). The Mac
and Linux don't, so there a left log is a crash only with what a crash leaves: Go's own
report in the log, a crashpad dump of that process written since it started, or macOS's
report of it. With none of them there is no notice, and the log is deleted. SIGTERM is a
quit: the app quits as from its menu.

## Failed loads: the network's account

When a navigation in a tab fails and the notice shows, the engine collects what content
knows of it from the `NavigationHandle`:

| | From |
|---|---|
| The error, its name and number | `GetNetErrorCode` |
| Every address on the way, redirects included | `GetRedirectChain` |
| QUIC or TCP, and the HTTP version | `GetConnectionInfo` |
| The address it connected to | `GetSocketAddress` |
| The DNS error, and whether secure DNS gave it | `GetResolveErrorInfo` |
| The certificate's errors, for TLS | `GetSSLInfo` |
| The time of each step | `GetNavigationHandleTiming` |

Go adds what it knows: the profile's secure DNS mode and provider, and the system proxy
setting when the OS gives one. The failure travels with the navigation's existing
`NavigationFailed` event, and the tab keeps it for its notice.

### The net log

Chromium's net log is what net-export saves: every step of each request, including the
retries the error code hides: QUIC tried and marked broken, the same request again over
TCP, each DNS lookup and its answer, each proxy tried.

- **Always on**, at the default capture level, which leaves out cookies and credentials.
  It runs through the network context's `NetLogExporter`, unbounded, into one of two
  files in the profile; once the running file passes 10 MB it goes on in the other,
  emptied, so the two keep about 20 MB. The exporter's own bound is not used: it first
  makes a scratch folder in the temp folder, which the Mac's sandboxed network service may
  not write, and it failed there on every start.
- **Read when asked.** The log is only complete once stopped, so Details and Save report
  stop it, start the next one at once, and read the finished file.
- **The excerpt.** Go finds the failed request in it by its address and time and follows
  its links to the stream jobs, sockets, QUIC sessions and lookups it used. It prints
  those events as lines, with times relative to the request's start.
- **A flag turns it off** (`docs/flags.md`). Leaving it on costs some disk writes during
  loads; the gate's benchmarks show whether it costs any page load time.

## What a report may hold

Everything the app knows of the failure or the crash, full addresses included: the person
reads it first and chooses whom to send it to. Details and Save report hold the same text.
Cookies, credentials and form contents stay out, as the net log's default capture leaves
them out. The timeline itself keeps its rule ([logging.md](logging.md)): no addresses
are written to `timeline.log`. The Android report's log sections and `crashes.log` keep
addresses whole for the same reason.

## Platforms

Android, the Mac and Linux. Windows and iOS take it up when they ship.

## How it is tested

- **Go** (`core/report`, `core/app/report_page_test.go`): a failed load's text, every part;
  the net log excerpt from a net log of a QUIC failure, following the request to its stream
  job, name lookup and QUIC session and leaving another request out; Details opening the
  Report tab, its Copy and Save report; a crashed page's Details opening the crash report
  with the failed loads and the engine's dumps.
- **The shells on the mock** (`crash-report.cjs`, `download-details.cjs`, `mwshell.cjs`):
  the crash notice's Details, the Report page's words, title, Copy, Share and Save report.
- **The real app**, each check run once without the change and once with it:
  - `drive_first_app.py` (the Mac, Linux): a Go panic from a bad access is still
    recovered and leaves no dump; a page whose renderer fails a CHECK leaves a dump, and
    its Details shows the renderer, the CHECK's message and frames; a refused load's
    Details has the net log's account of the request;
  - `drive_android.py`: `the_page_renderer_dies` through Details and the Report page;
    `a_failed_load_has_details`, a refused load's report with its net log account;
    `a_renderer_check_fails`, a renderer's CHECK's dump in the saved report.
- A QUIC failure on a real server is not driven: the test servers speak no QUIC.

## Not in this

- Sending reports anywhere, or symbols on the device.
- Reports for a page's own resources that fail (an image, a script) while the page loads.
