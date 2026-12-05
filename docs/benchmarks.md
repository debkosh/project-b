# Benchmarks

Where start-up time and memory go, per shell and against a bare native Mac app, and the
tools that measure them. `tools/measure.py` (docs/logging.md) stays the regression check
against a baseline; these are the deeper looks, run by hand when a question needs them.

| Tool | What it gives |
|---|---|
| `python3 tools/measure.py --shell <id>` | The timeline's start-up milestones for any shell |
| `python3 tools/bench/startup_profile.py trace` | Chromium's startup trace: main-thread tasks, launches, the shell's navigation, stretches with no task |
| `python3 tools/bench/startup_profile.py cpu` | Instruments' CPU samples of the main thread in 20 ms buckets, and Go's calls into the engine |
| `python3 tools/bench/first_paint.py` | The start-up marks for a reused profile (every day) and a new one (first start), side by side |
| `python3 tools/bench/memory.py <shell>...` | Footprint per process kind, the shell's JS heap and element count |
| `python3 tools/bench/native.py` | The same marks and footprint for a bare AppKit app, plain and with a WKWebView |
| `go test -tags sqlite_fts5 ./perf -run xxx -bench .` (in `core/`) | Go's own cost per user action (open and close, switch, navigate, type, policy, prefs, the menu) at 1 to 5,000 tabs, on a counting engine that does nothing: ns, allocations, engine calls and shell bytes per action |
| `go run -tags sqlite_fts5 ./perf/cmd/bigprofile` (in `core/`) | Each part of Go that reads the profile's data, with a profile of weeks and one of years: time and bytes sent ([below](#a-profile-of-years-2026-11-30)) |
| `node shell/e2e/big-profile.cjs [desktop\|phone] [heavy\|light]` | The same in the window, Standard and the slowed phone's Mobile: wall and main thread time |
| `go run -tags sqlite_fts5 ./perf/cmd/stress` (in `core/`) | A mixed workload at several tab counts: per-action latency, GC pauses and CPU, threads |

Point `PB_BIN` at the package (`build/package/Project B.app/Contents/MacOS/project_b`)
for what a user gets. The CPU view needs symbols, so it runs `chromium/src/out/pb/project_b`.
Run from a person's desktop session where you can (`deskrig run -- ...`): an agent's session
has no screen, and AppKit can be slower there. Measure on a quiet machine: with emulators, the
VM or a build running, `uptime`'s load runs past 20 and every mark moves later, Go's start
among them, so compare only numbers taken under the same load.

**Go alone.** `core/perf` takes the engine out, so it says what Go's code costs and nothing
of Chromium's. Compare a change with `-count 5`, before and after on the same machine and
load, and put the medians in the commit message, as the Go performance commits of 0.2.65 did
(policy 13 to 18 times faster at 1,000 hosts, a navigation 3.5 times, a settings change from
384 to 2.3 µs on the main thread, a tab switch at 1,000 tabs from 2.30 to 0.41 ms). When the
real app's span (`tabs.py`) moves and `core/perf` doesn't, the time is in the engine: Cmd+W's
3 ms since 0.2.65 is that ([todo.md](todo.md)). A rig stops its app at cleanup, as the app
does on the way out, so the writers finish before the temp folder goes.

## A profile of years, 2026-11-30

He asked that a lot of history, passwords and bookmarks never slow any part of the app.
`core/perf`'s Heavy is years of use: 100,000 pages of history, 5,000 bookmarks (2,000 in one
folder, as another browser's Other bookmarks often holds them, the rest in folders of 100),
5,000 passwords, 100 downloads (all the list keeps), 500 sites with a setting and 200 tabs;
Light is weeks: 1,000, 50, 50, 10, 20 and 5. `perf/cmd/seed` writes either into any profile
folder, for the mock engine or the app.

Two guards keep it so. `TestABigProfileIsAsQuick` (core/perf, in `go test ./...` and a
gate's own Go step, but not in the Go steps of `tools/test.sh mock`, which seldom has the
Mac to itself) holds each
Go section with Heavy within four times Light's time and 3 ms more, and what it sends near
Light's but for the lists still sent whole, each held to a size per item.
`shell/e2e/big-profile.cjs` (in `tools/test.sh mock`) holds each section with Heavy under
200 ms of the main thread on a desktop and 400 ms on the phone. Both fail on the code before.

Go's main thread, ms, median of five, on the Mac Studio:

| | weeks | years, before | years, after |
|---|---:|---:|---:|
| start-up, the session's 200 tabs among it | 5.4 | 86.5 | 13.5 |
| a letter in the address field | 0.2 to 0.5 | 3.4 to 6.5 | 1.3 to 3.1 |
| Settings, bytes of its snapshot | 60 KB | 1.27 MB | 167 KB |
| a star, bytes sent | 22 KB | 2.2 MB | 1.1 MB |

The renderer's main thread, ms (CDP's TaskDuration, until the section has drawn): Standard on
the Mac, and Mobile on a phone's width with the CPU slowed four times, as a mid phone's is.

| | Mac, weeks | Mac, years before | Mac, years after | phone, weeks | phone, years before | phone, years after |
|---|---:|---:|---:|---:|---:|---:|
| start-up | 49 | 71 | 69 | 168 | 245 | 217 |
| a tap in the address field | 23 | 25 | 26 | 79 | 1103 | 102 |
| typing site42 | 11 | 14 | 15 | 23 | 108 | 59 |
| the new tab page | | | | 37 | 232 | 91 |
| the switcher | | | | 52 | 123 | 101 |
| a star | 6 | 16 | 18 | 16 | 40 | 44 |
| History | 37 | 48 | 54 | 101 | 180 | 172 |
| Bookmarks | 24 | 143 | 63 | 78 | 438 | 166 |
| Downloads | 22 | 45 | 47 | 74 | 191 | 186 |
| Settings | 31 | 67 | 48 | 81 | 230 | 144 |
| Settings' Passwords | 27 | 764 | 45 | 87 | 3001 | 101 |

What grew, and what it is now:

- **The phone's address field** drew a tile for every bookmark of every folder at a tap, and
  the first letter took them all down again: it draws 40, and more as the row is scrolled.
- **Settings' Passwords, Sites and the Bookmarks page** drew every row at once: they draw
  100, and more as the list is scrolled (`ui/growing.js`); the whole list is still there to
  search and count.
- **What a folder holds, its path, its count and whether an address is starred** were each
  found by reading the whole bookmark list, at every draw and for every folder: each list is
  indexed once (`ui/bookmarks.js`).
- **A session's tabs** each told every list subscriber, each reading every tab: they come
  back in one batch (`tabs.Batch`).
- **The address field's suggestions** copied and sorted every bookmark at each letter: the
  list is made once after each change.
- **Settings** got every bookmark for a list of folders: it gets the folders.

What still grows, by design: Settings' Passwords gets every login and Settings every site,
and Settings keeps the whole bookmark tree beside its folders. With 10 or 100 downloads and
5 or 200 tabs the Downloads page and the switcher draw more rows, as they should.

### A folder at a time, 2026-12-01

Standard, Mobile and the Bookmarks page no longer get the whole tree: they ask Go for the
folders they show and get every folder's count and first sites, and the Bookmarks page's
search is Go's, a hundred at a time, forgiving a slip in each word as every search field does
(docs/bookmark-folders.md, "A folder at a time"). A change resends only the shown folders whose
bytes changed.

The Bookmarks page on Go's main thread, the same rig:

| | weeks | years, whole tree | years, a folder at a time |
|---|---:|---:|---:|
| the page's snapshot, ms | 0.16 | 2.3 | 0.17 |
| its snapshot, bytes | 2 KB | 1.1 MB | 16 KB |
| a folder shown, ms | 0.01 | | 0.03 |
| a search, a hundred finds, ms | 0.02 | | 1.2 |
| a search with a slip, ms | 0.01 | | 0.4 |

The page on the renderer's main thread with years: its first rows 77 ms on the Mac and 149 ms
on the slowed phone (63 and 166 above, with the whole tree held), and a search's first hundred
14 ms and 45 ms, where it searched every bookmark in the window before. Its time now stays
flat with the number of bookmarks; `TestABigProfileIsAsQuick` no longer allows it the
whole-list size.

## 0.2.64 against 0.2.65, 2026-11-15

The released packages, one unattended run from the desktop session on the Mac Studio, load 7 to
12 (busier than the quiet baseline, the same for both). `first_paint.py -n 10`,
`memory.py -n 3 standard`, `tabs.py --counts 1 10 50`. 0.2.65 brought Standard's command box (no
first tab) and the Go performance work.

Start-up, ms from process start, warm / fresh:

| | 0.2.64 | 0.2.65 |
|---|---:|---:|
| go.started | 178 / 179 | 158 / 163 |
| shell.first_paint | 267 / 263 | 246 / 245 |
| app.ready | 273 / 278 | 246 / 245 |
| tab.committed | 251 / 254 | none: Standard starts on its box |

Memory, footprint in MiB of the browser and every child, without the graphics memory each owns
unmapped: that part is purgeable, and macOS counts it only while it isn't volatile, so the GPU
process read about 820 or about 30 on the same package from one start to the next.
`memory.py` and `tabs.py` now give it apart ("purgeable graphics, apart"). Measured again
with that, at load 3 to 5:

| | 0.2.64 | 0.2.65 |
|---|---:|---:|
| after start | 116 | 95 |
| 10 tabs | 452 | 245 |
| 50 tabs | 1181 | 849 |

The difference at 10 and 50 tabs is the renderers: about 26 MiB a tab in 0.2.64, 14 in 0.2.65.
Every tab got its own renderer.

The tab spans, median of five, ms: the whole span, and when Go's part finished inside it.

| | 0.2.64, 10 tabs | 0.2.64, 50 | 0.2.65, 10 | 0.2.65, 50 |
|---|---:|---:|---:|---:|
| New Tab (on 0.2.65 Standard's box) | 12.2, Go 6.3 | 16.8, Go 3.8 | 17.0, Go 0.04 | 21.6, Go 0.04 |
| Switch tab (a click on its row) | 22.6, Go 6.4 | 46.0, Go 33.8 | 11.9, Go 2.3 | 11.1, Go 2.2 |
| Close tab (Cmd+W) | 10.5, Go 0.7 | 13.0, Go 0.3 | 24.6, Go 2.9 | 15.8, Go 3.8 |

Go after 50 tabs: 1003 GCs, longest pause 1.19 ms, heap 2.6 MB (0.2.64); 171 GCs, longest
pause 0.10 ms, heap 2.1 MB (0.2.65). A cgo call costs 62 to 86 ns.

## Start-up baseline, 0.2.63, 2026-11-15

`tools/bench/first_paint.py -n 10` on the released package, from the desktop session
(`deskrig run`), on a quiet Mac Studio (M3 Ultra, load about 3); ms from process start.

| | warm (profile reused) | fresh (new profile) |
|---|---:|---:|
| main.entered | 34 | 40 |
| content.ready | 81 | 83 |
| go.started | 172 | 175 |
| shell.committed | 235 | 239 |
| shell.ready | 249 | 252 |
| shell.first_paint | 263 | 271 |
| shell.on_screen | 332 | 339 |
| tab.committed | 239 | 280 |

Quote the warm row's first paint, 263 ms, as the baseline. The same package under a load of 22
to 29 gave 379 warm and 309 fresh, so a gap between the two under load is noise.

## Results, 0.2.50, 2026-11-13

`minimal-svelte` here is the shell now called Minimal (`mnshell`); `minimal-js` is gone.

On a Mac Studio (M3 Ultra), from an agent's session; ms from process start, medians of starts
after a warm-up, each on a new profile with only the shell set in its prefs.

### Start-up per shell

| | standard (Vue) | minimal-svelte | minimal-js | terminal | fox |
|---|---|---|---|---|---|
| go.started | 162 | 159 | 165 | 158 | 164 |
| shell.committed | 221 | 216 | 220 | 216 | 218 |
| shell.ready | 234 | 226 | 224 | 223 | 232 |
| shell.first_paint | 256 | 252 | 251 | 240 | 240 |
| shell.on_screen | 321 | 323 | 307 | 296 | 296 |
| Shipped JS | 96 KB | 61 KB | 20 KB | 93 KB | 95 KB |

Every shell commits at about 220 ms and spends 25 to 35 ms more to its first paint. The
framework is not where the time goes.

### Before the shell runs

| ms | Main thread |
|---|---|
| 0 to 30 | dyld loads the engine library; Go's runtime starts |
| 30 to 80 | Chromium and content initialise; NSApplication init about 13 ms |
| 80 to 125 | Go's start, synchronous: the NSWindow is created, 35 to 40 ms of AppKit (title bar and toolbar layout). Only then the shell page and its navigation, so the renderer launch starts here |
| 125 to 168 | Showing the window about 12 ms, the Dock colour, menus, the managers. The shell's request, posted at about 127, waits for Go to return |
| 168 to 220 | The run loop starts; macOS's launch step (finishLaunching, the first Core Animation commit, activation) runs no Chromium task for about 50 ms, though the shell's renderer has been up since about 170 |
| about 222 | The request is served from disk in under 1 ms; the shell commits |

Launching processes is cheap (each spawn under 1 ms; a renderer reaches its main thread
about 45 ms after); the main thread's order of work is the cost.

### Against a bare native app

| | Bare AppKit | AppKit and WKWebView | Project B |
|---|---|---|---|
| main() | 26 | 36 | 28 |
| Window created | 92 | 107 | 132 |
| Window shown | 97 | 161 | 153 |
| macOS launch step done | 134 | 202 | about 220 |
| First paint | 141 (frame out at 146) | 354 | 256 |

The NSWindow (about 37 ms) and the launch step (about 37 ms) cost a bare app the same: they
are the floor. We are about 110 ms above a bare app's first frame and about 100 ms ahead
of a WKWebView app's first paint.

### Memory, 5 s after start

| MiB | standard | minimal-svelte | minimal-js | terminal | fox |
|---|---|---|---|---|---|
| Browser | 33 | 33 | 33 | 33 | 33 |
| GPU | 28.5 | 28 | 28.5 | 29.5 | 30 |
| Renderers (3) | 43 | 43 | 41 | 41 | 42 |
| Network | 6.5 | 6.5 | 6.5 | 6.5 | 6.5 |
| **Total** | **111** | **111** | **109** | **110** | **111** |
| Shell JS heap | 1.5 | 1.2 | 0.8 | 1.5 | 1.5 |
| Shell elements | 68 | 37 | 44 | 64 | 57 |

A bare AppKit app is 15 MiB. The WKWebView app is 54: the app 23, WebContent 13, GPU 13,
Networking 5. Our extra is the three renderers at start (about 19, 12 and 10 MiB; the
third is likely Chromium's spare renderer, not yet confirmed), a GPU process twice
WebKit's, and the browser process 10 MiB over WebKit's app.

## Ideas, not yet tried

- Start the shell's navigation before creating the NSWindow, so its renderer boots while
  AppKit builds the window.
- Return from Go's start sooner and post showing the window and the rest, so macOS's
  launch step runs while the renderer boots rather than after.
- Together, an estimated first paint near 180 to 200 ms.
- Find out what the third renderer is and whether it can start later, about 10 MiB.
- Break down the GPU process's 28 MiB.
