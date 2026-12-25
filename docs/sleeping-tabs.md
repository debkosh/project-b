# Sleeping tabs and the task manager

A first version, for the Mac and Linux, written 2026-12-25 ([below](#the-first-version)).
The owner has chosen the look.

His words, 2026-12-23: "i want us to close the gaps in ... sleeping tabs with a clean task
manager to show how much meory we are using".

## The first version

Agreed with the orchestrator, 2026-12-25: good enough to use, not every measurement.

- **Anything we can't tell keeps a tab awake.** Lost work is the one thing to be strict about: a
  page that may have typed text, sound, a call or a download stays awake, and so does one the
  engine doesn't know (`unknown`).
- **Standard and Curve** draw a sleeping tab and have Put Tab to Sleep. In the other layouts tabs
  sleep and wake too, and show it later.
- **Later:** phones; Shift+Esc on Linux; extensions' `tabs.discard` and `discarded`; what a tab
  freed, so its tip says "Sleeping" alone; and "Counted as Activity Monitor does", until measured.

Seen in the real app on a Mac, 2026-12-25, by `tools/check_sleeping_tabs.py`: a page holding 80 MB
gave it back and its process ended; shown again it was where it was scrolled to, its box still
ticked. Text typed in a page or in a frame, sound, a call and a download each kept their tab awake.
Not tried yet: the two hours passing by themselves (core's tests move the clock), and Linux.

Where it is: the clock and rules in `core/sleep`, what the app adds to them in
`core/app/sleeping.go`, the rows in `core/memory`, the page's half in `core/app/tasks.go`, the
engine's in `engine/browser/tab_sleep.cc`, the page in `shell/src/apps/tasks`, and what a shell
draws in `shell/src/sdk/sleep.js`.

## What we had before

From the design, 2026-12-23.

- **Tabs that wait.** A restored tab behind the active one starts with no page and loads when
  it is first shown (`waiting` in `core/tabs`). It keeps its address and title, not its back
  list.
- **Nothing that gives memory back.** A page once loaded keeps its memory until its tab closes.
- **What a tab costs:** about 14 MiB for a plain test page ([benchmarks.md](benchmarks.md));
  a big web app takes far more.
- **No task manager**, and no memory figure in the app.

## Sleeping

A tab not looked at for a while gives its page's memory back. It keeps its place, title and
icon, and its back and forward list. Showing it loads its page again, at the scroll position
it had, as Chromium restores a page.

### Which tabs never sleep

| The tab | How we know |
|---|---|
| is the active one of any window, or has its page on screen, as in a split or a pane | Go: the layout each window's shell reports (`core/window`), whichever shell it is |
| is playing sound, or did in the last minute | content |
| has its video in a floating window | content |
| is in a call: uses the camera or microphone, shares the screen, or has a live WebRTC connection, so a muted call counts too | content, and Chromium's performance manager for WebRTC |
| has a download running that began in it | Go's downloads |
| has something typed in a form or an editor | Chromium's performance manager |
| would ask "Leave site?" on closing | content |
| is still loading, or has a dialog or a permission question open | Go |
| shows a PDF, whose place would be lost | content |
| has developer tools open | Go |
| is connected to a USB, serial, HID or Bluetooth device | content |
| is an installed app's window, or one of our own pages | Go |

Chrome's list is the same but for WebRTC and "Leave site?", which are ours. As in Chrome, a pinned tab and one of a site allowed to send
notifications stay awake too ([Decided](#decided)).

**What "typed" catches**, read in Chromium's source and still to be tried: typing in a field or
an editor on the page, its frames too, from then until the page is left, sent or cleared text
included. It doesn't catch a ticked box or a picked option alone, nor what a page draws and
keeps by itself. A page that asks "Leave site?" is kept awake either way.

### When

- The clock runs from when the tab was last on screen, and only while the computer is awake: a
  night with the lid closed puts nothing to sleep in the morning.
- A tab that could not sleep when its time came is looked at again later, not forgotten.
- Chrome waits 6, 4 or 2 hours by its three levels, Edge 2 hours unless told otherwise.

## The task manager

One place that answers "how much memory are we using": the total first, then each tab, the
biggest first, then our own parts.

### What the figures are

**Each process's private memory**, as Chromium measures it:

| | What it is | Compares with |
|---|---|---|
| Mac | physical footprint | Activity Monitor's Memory column |
| Linux, Android | private memory in RAM, and what of it is swapped out | not the RSS other tools show, which counts shared memory again in each process |

- **The total is the sum over all our processes**, and the rows add up to it.
- **Tabs can share a process**, as two tabs of one site can. The system measures processes, not
  tabs, so such a figure is shown once, for the tabs together. It is never split by guesswork
  nor counted twice.
- **What a page embeds can be shared too.** Chromium puts one site's embedded frames, a video's
  or an advert's, in one process across tabs. Joining every tab that touches such a process
  would make one group of half the window, so each process goes to one row by this rule:

  | Whose pages are in the process | Its row |
  |---|---|
  | one tab's own page | that tab, whatever else embeds the site |
  | several tabs' own pages | those tabs together |
  | none, only frames one tab embeds | that tab |
  | none, only frames several tabs embed | the embedded site, a row of its own ([The look](#the-look)) |

- **"Freed" is said only when known:** the processes that ended with the tab, at their last
  reading. One of three tabs sharing a process gives little back when it sleeps alone, so it
  says only "Sleeping".
- **What is no tab's is named:** the browser itself, its window's interface, graphics, network,
  extensions (their pages and their workers, a line of their own), and other helpers.
- **A sleeping tab** shows "Sleeping", not zero.
- **Graphics on a Mac** swings by hundreds of MB with memory macOS may take back at any time
  ([benchmarks.md](benchmarks.md)). It has a row of its own. Whether that part is left out of
  the total is settled once measured.
- The page says what it measures in one line.

## How it would be built

Existing Chromium parts, no patch to Chromium:

| Need | Part |
|---|---|
| Give the memory back | `WebContents::Discard`, on by default on Android and turned on by Chrome on the desktop. It keeps the tab's object and its history, and content reloads the page when it is next shown |
| Typed in a form, WebRTC | `components/performance_manager`, with only the parts that count these |
| The rest of the never-sleep list | `WebContents` and its observer |
| Memory of every process | `memory_instrumentation`, whose service content already runs |

The engine answers two questions, "why must this tab stay awake?" and "what does each process
use, and for which tabs?", and does one thing, "sleep this tab", saying whether it did, as
content may refuse. Go owns the clock, the rules and the setting. `chrome.tabs.discard` and a
tab's `discarded` become true to extensions.

**The spike, before any UI,** on the Mac: a slept tab's process really ends and its memory comes
back, measured with 20 tabs before and after; the back list and the scroll position survive the
reload; a half-filled form keeps its tab awake; and the WebRTC signal arrives.

**Its first run, 2026-12-24,** one small one on Chromium 160.0.8195.60, beside builds, so its
memory figures don't count:

- Five of six tabs slept, and all five processes ended. The scroll position and Back survived.
- Typing in a text field, a rich-text box or a frame keeps a tab awake; an untouched page or a value
  a script set doesn't. Blink says so only with `PerformanceManagerInstrumentation` on, which
  Chrome's renderer client turns on and content doesn't: without it a half-filled form would sleep.
- Sound keeps it awake, muted too, until the sound stops. So does an open WebRTC connection, even
  one that never connected.
- One site framed in three tabs was one process, in no tab's page, as the row rule expects.
- To explain when measuring: the browser's own process grew from 53 to 182 MiB while the tabs
  went to sleep, from sleeping them or from work held back after the start.

## Decided

The orchestrator's calls, 2026-12-23, as defaults the owner can overrule; they are not his words:

- A tab sleeps after 2 hours unused. A setting changes it, with Never among its choices.
- Pinned tabs stay awake.
- A site allowed to send notifications stays awake: a chat asleep can't tell you of a message
  unless it uses push.
- The desktop first, the phone after. Android already ends hidden pages when it needs their
  memory.
- The task manager marks a tab kept awake and says why (pinned, notifications, playing, a call,
  something typed), so what that costs can be seen, and it can be put to sleep by hand anyway.
- The total counts each process once, ours among them: the browser, the interface, graphics and
  network.

## The look

ux's design. The owner chose, 2026-12-23, from its pictures: a sleeping tab's icon goes grey (A),
and the task manager has the total first (A). His word came through the orchestrator. The row for
embedded content and Linux's line under the total came after, and are ux's calls, not his.

![Three looks for a sleeping tab](screenshots/sleeping-tabs/tab-looks.png)
![Two layouts for the task manager](screenshots/sleeping-tabs/task-manager-layouts.png)

- **A sleeping tab:** its icon goes grey, at 45% in light; in dark at 80% with half its contrast, so that a
  dark icon still shows (ux, 2026-12-25). Its title keeps its ink. A restored tab not loaded yet looks the same. A pinned tab keeps its full icon always.
  Minimal, which has no icons, shows its loading square hollow, and Terminal's pane square gets a
  dotted outline. The tab's accessible name adds "sleeping".
- **Resting on it:** its title, its site, then "Sleeping. Freed 224 MB", or "Sleeping" alone.
- **The task manager** is a page of ours in a tab, from the menu, and Shift+Esc on Linux: the total, a line
  saying what it counts, a bar of tabs against ourselves, the tabs with the biggest first and the
  sleeping ones last, then "Project B itself", folded. A row's second line says why its tab stays
  awake, or how long since it was looked at. A press goes to the tab; Sleep and close show on
  hover and on keyboard focus. A tab's bar is measured against the biggest tab's, and "Project B
  itself" has none: beside its graphics every tab's was a sliver (ux, 2026-12-25). On a Mac,
  Graphics says "macOS can take part of this back, so it goes up and down."
- **Embedded content several tabs share:** "player.example, inside 3 tabs", the tabs' names muted
  under it, cut with an ellipsis; with several sites in the process, "player.example and 2 more,
  inside 3 tabs". The site's icon, or the plain blank-page one. Sorted by size among the tabs and
  counted as theirs; no Sleep, no close, no hover colour, not a button. Those under 20 MB are one
  last row, "Other embedded content", so adverts don't fill the list.
- **It refreshes** every few seconds, only while on screen, and holds its order while the pointer
  is over the list.
- **By hand:** Put Tab to Sleep in the tab's menu. It asks first only when something typed would
  be lost or a call would end.
- **The setting,** in Start and search: Sleeping tabs, after 30 minutes, 1, 2 or 6 hours, or
  Never.

**The line under the total.** On a Mac: "Project B's memory, of this Mac's 16 GB. Counted as
Activity Monitor does." The second sentence stays only if the spike shows it true, for the total
and for one tab. On Linux: "Project B's memory, of this
computer's 16 GB. A system monitor may show more, as it can count shared memory too.", which is
the Mac's too if the spike shows its own untrue.

**Shift+Esc** on Linux only, Chrome's key for this there, once checked that GNOME and KDE leave it
alone. A Mac has no default key, as in Chrome: the menu is the way in, and a person can set one in
Settings.
