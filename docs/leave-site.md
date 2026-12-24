# Closing many pages at once, and quitting

Status: a spec for review, 2026-12-24. Nothing here is built. The orchestrator asked for it; the
owner hasn't seen it.

## What is wrong today

Closing one tab asks its page, and one with unsaved work shows "Leave site?". Closing a window, a
group or a workspace, and quitting, ask nothing: the work is gone. A download still running when
the app quits comes back as failed.

Seen in the Mac app on 2026-12-24 (0.3.18-dev.202612241324, a macOS VM, real keys and clicks), with
text typed in a page that says it has unsaved work. Cmd+W on the tab asked. The window's red
button, Cmd+Q and Quit in the menu each ended the app with no question, with that tab in front or
behind another, and the red button closed one of two windows the same way. Opened again after
Cmd+Q, the page was back and its text wasn't. Groups, workspaces, downloads, a relaunch and Linux
are read in the code only.

## What it does

- **It asks only when something would be lost:** a page that says it has unsaved work or, when
  quitting, a download still running or paused. Otherwise closing is as quick as today.
- **One question for the whole action**, in the window being closed, or the front one for a quit.
  It names the first three pages by title and site, then "and 2 more", then the downloads.
- **Stay** changes nothing: every tab is still there, and the first page named is shown. **Leave**
  does all of it, and no page asks again. Escape, Back and a press outside are Stay.

| Action | Title | Answers |
|---|---|---|
| Close a window | Close this window? | Stay, Close window |
| Quit, or close the last window | Quit Project B? | Stay, Quit |
| Relaunch for an update or a setting | Relaunch Project B? | Stay, Relaunch |
| Close a group, or Close Other Tabs | Close 4 tabs? | Stay, Close tabs |
| Delete a workspace | its own question in Settings, with the pages added | Cancel, Delete |

Under the title: "Changes on these pages may not be saved:", and the pages; "These downloads will
stop:", and the files.

## How

- **The engine asks each page silently.** Content's `DispatchBeforeUnload(auto_cancel=true)` runs
  a page's own check and says whether it would have asked, with no dialog. One new call and one
  new event carry that; the pages are asked together, before anything closes.
- **A page that hangs can't hold it up.** Content gives a page 500 ms, then takes it as nothing to
  lose. Go keeps a limit of its own over them all, 2 s, and goes on with what it knows.
- **Go owns the question.** It keeps the action, the answers and the words, and each shell draws
  one more dialog, with a contract rule: five desktop shells, Mobile, and Mobile Native.
- **Every quit goes through it once:** Cmd+Q, the Dock, the last window, Settings' Relaunch. The
  engine's own quit, and the fixes for crashes in it, stay as they are and start after the answer.
- **An update that relaunches other profiles too** asks each running copy before any of them
  quits. If one has something to lose, its pages are named with its profile.

## When the system is ending

- **Logout, restart or shutdown on a Mac** asks too, as apps with unsaved documents do. Stay must
  tell macOS that the quit was refused. How macOS treats our quit then isn't known, as we replace
  its `terminate:`; to be tried in the macOS VM first.
- **SIGTERM** (Linux at a shutdown, an installer) asks nothing and quits at once, as today: the
  system kills what is slow to go.
- **Android** can't ask when the app is swiped away. Closing a group there does.

## Decided

By the orchestrator, 2026-12-24:

- **At a logout, restart or shutdown on a Mac** it asks about unsaved pages, and not about a
  download alone.
- **A paused download counts** as one a quit would lose, as it comes back as failed.
- **Linux's shutdown stays as it is:** SIGTERM quits at once, with no question.

## To settle

With ux: the words, whether the way out is in the accent or `--danger`, and the look with one
page, five pages, and downloads alone. In the VM: what macOS does with our quit at a logout.

## Tests

Go, with the mock engine's pages given unsaved work: each action with none, one and several
pages, Stay, Leave, a page that never answers, downloads alone, and a second quit while the
question is up. The shell contract holds each shell to the dialog. In the real app: a window, a
quit and a relaunch with a page that has unsaved work, and one that hangs. In the VM: a logout.
