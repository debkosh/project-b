# Crash and error reports

When a page crashes or fails to load, the app can say exactly why: the crash's own stack
and message, or the network's own account of the failed load. It is all kept on the
device, and goes no further unless the person shares or saves the report.

## What a person sees

- **A failed load's page.** The notice over the page keeps its sentence and its error
  line ("ERR_QUIC_PROTOCOL_ERROR"), and gains **Details**. Details opens the load's
  report as plain text, with **Copy** and **Save report**.
- **A crashed page.** Its notice keeps **Share report** and **Save report** and gains
  **Details**, which shows the crash's own part of the report.
- **Save report** holds everything it holds today, and now also the last few failed
  loads and the newest crash dumps, read as text.

ux decides where Details sits in each shell's notice and how the text view looks.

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
Chromium's symbols run to gigabytes. Each release keeps its symbol files (breakpad's
`dump_syms`, run by the release build) on the build Mac, next to the release's other
outputs and outside the repo. `tools/symbolize.py <report>` turns a report's frames into
function, file and line from them. On most crashes the message alone names the cause.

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
  It runs through the network context's `NetLogExporter`, bounded at 20 MB, which keeps
  the newest events and drops the oldest.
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
are written to `timeline.log`. The Android report's log sections stop cutting addresses to
their origin (`crash.Origins` goes) for the same reason.

## Platforms

Android, the Mac and Linux. Windows and iOS take it up when they ship.

## How it is tested

- **Go:** the net-log excerpt from a recorded net log of a QUIC failure, a connection
  reset and a DNS failure; the report's sections; addresses cut to origins.
- **Drivers**, on Android and the Mac, each run once without the change and once with it:
  - a page whose renderer is killed by a forced CHECK writes a dump, and the report shows
    the CHECK's message and frames;
  - a recovered Go panic writes no dump;
  - a load refused by the test server, a name that doesn't resolve, and a QUIC server that
    breaks each show Details with the right error, protocol and excerpt.

## Not in this

- Sending reports anywhere, or symbols on the device.
- Reports for a page's own resources that fail (an image, a script) while the page loads.
