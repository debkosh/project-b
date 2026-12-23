# Sleeping tabs and the task manager

A draft, 2026-12-23. Nothing here is agreed or built yet; the UI waits for ux's design and the
owner's word.

His words, 2026-12-23: "i want us to close the gaps in ... sleeping tabs with a clean task
manager to show how much meory we are using".

## What we have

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
| is the active one of any window, or on screen in a split | Go |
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

Chrome's list is the same but for WebRTC and "Leave site?", which are ours. Chrome also keeps
awake a site allowed to send notifications, and a pinned tab: both are questions below.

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
- **A tab's figure has all its processes**, its other sites' frames too, when no other tab uses
  them.
- **What is no tab's is named:** the browser itself, its window's interface, graphics, network,
  extensions, and other helpers.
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

**The spike, before any UI:** discard a tab on the Mac, and see what memory returns, that back
and scroll survive, and that the form and WebRTC signals arrive.

## Open questions

1. How long before a tab sleeps? Proposed: 2 hours, with a choice of 30 minutes, 1, 2, 4 or
   12 hours, and Never.
2. Do pinned tabs stay awake? Proposed: yes.
3. Does a site allowed to send notifications stay awake? Proposed: yes; a chat asleep can't
   tell you of a message unless it uses push.
4. Desktop first, and the phone after? Proposed: yes. Android already ends hidden pages when
   it needs their memory.
5. The look: a sleeping tab in each shell, and the task manager. ux draws the options.
