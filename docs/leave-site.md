# Closing many pages at once, and quitting

Status: built, 2026-12-25. Run in the Mac app in a VM, and on a phone. The owner has seen the
pictures of the question and may still overrule what is under "Decided".

## What was wrong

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
  It names up to three pages, then up to three downloads, each list ending "and 2 more" when
  there are more.
- **Stay** changes nothing: every tab is still there, and the first page named is shown. **The
  other answer** does all of it, and no page asks again. Escape, Back and a press outside are Stay.
  Cmd+Q or the red button again, with the question up, does nothing.
- **Stay has the keyboard**, with its ring showing, so a stray Return loses nothing. The one-tab
  "Leave site?" follows: its Cancel becomes Stay, and has the keyboard. A tab that opens under the
  question, as a link from another app does, doesn't take it: Go keeps the keyboard in the shell
  while the question is up (`HoldsKeyboard`, core/shell).

| Action | Title | Answers |
|---|---|---|
| Close a window | Close this window? | Stay, Close window |
| Quit, or close the last window | Quit Project B? | Stay, Quit |
| Relaunch for an update or a setting | Relaunch Project B? | Stay, Relaunch |
| Close a group, or Close Other Tabs | Close 4 tabs? | Stay, Close tabs; Cancel where a phone already asks |
| Take a tab to another workspace with its own storage | Reopen in Work? | Stay, Reopen |
| Take a pin or a folder of them there, with its open tabs | Move to Work? | Stay, Move |
| Delete a workspace | its own question in Settings, with the pages added | Cancel, Delete |

Under the title: "Changes on this page may not be saved:" or "Changes on these pages may not be
saved:", and "This download will stop:" or "These downloads will stop:", in --muted, 12px between
the two lists, with no box and no scrolling. A page's row is its icon, its title, and its site in
--muted, each cut at its end on one line. A file's is its name, cut in the middle so its ending
shows, and how far it is. Stay is outlined and the other answer filled in the accent, as this may
lose something but deletes nothing; deleting a workspace keeps its red.

Another profile's pages are counted under its name, "2 pages in Work", never by title. There are no
private windows today; if they come, a private page is only counted too, "1 private page", outside
its own window (ux, 2026-12-24).

## How

- **The engine asks each page silently.** `ask_unsaved` runs a page's own check through content's
  `DispatchBeforeUnload(auto_cancel=true)`, as Chrome asks a tab it may discard, and
  `PB_EVENT_UNSAVED_ANSWERED` says whether it would have asked. No dialog shows, and the engine
  never goes on to the page's unload: content would otherwise close a page with nothing to lose
  while the person is still being asked about the others. The answer reaches Go a turn later, as
  Go may close the tab as it hears.
- **A page that hangs can't hold it up.** Content gives a page 500 ms, then takes it as nothing to
  lose. Go keeps a limit of its own over them all, 2 s, and goes on with what it knows.
- **Go owns the question** (core/app/leaving.go): the action, the pages, the words and the
  answers. One action at a time. A shell draws `state.leaving` and answers `answerLeaving`; the
  contract's rule 40 holds each to it, and Mobile Native is checked on a phone. The one-tab
  "Leave site?" stays the page's own dialog.
- **Every close goes through it first.** The engine no longer closes a window for its own close
  button, nor quits for the Dock: it says so (`PB_EVENT_WINDOW_CLOSE_ASKED`,
  `PB_EVENT_QUIT_ASKED`), and Go closes or quits once it may. The engine's own quit starts after
  the answer and is as it was.
- **A relaunch asks before anything ends:** for an update, for Settings' flags and for the welcome.
  An update ends every profile's copy, so each running copy is asked over its socket what a quit
  would lose, and has a second and a half to say. Another profile's downloads are counted as its
  pages are, "1 download in Work". On Android an update asks "Install the update?".
- **An extension closing a window** asks as the person's close does.
- **On a phone at a large text size** a page's site goes under its title, as beside it the title
  would have no room.

## When the system is ending

- **Logout, restart or shutdown on a Mac** asks about unsaved pages, naming the downloads too, and
  never about a download alone. The quit's reason tells it from the Dock's. The quit is held while
  the pages are asked. With nothing to lose the app ends, and macOS goes on. Quit in the question
  ends the app; Stay refuses the quit (`refuse_quit`), and macOS says "Project B interrupted
  logout" with Cancel and Try Again. With no answer in 40 seconds it is refused too, the question
  staying up: macOS waits 45 for an app, then offers to force it to quit, unsaved work and all.
  A question already up gives way to the logout's own.
- **The app's delegate hears of it, not `-terminate:`** (engine/browser/mac_app.mm). AppKit takes the
  quit event before it calls `-terminate:`, where none is current and a logout looks like the Dock's
  Quit. `applicationShouldTerminate:` still sees the event and its reason. It answers
  `NSTerminateLater`, and the app runs as ever while macOS waits. Refusing is AppKit's no. AppKit
  doesn't let its loop end while it waits, so a quit says yes first. A held Apple event, answered
  later by hand, told macOS nothing: after Stay it still waited, and logged the person out when they
  quit the app later.
- **SIGTERM** (Linux at a shutdown, an installer) asks nothing and quits at once, as before: the
  system kills what is slow to go.
- **Android** can't ask when the app is swiped away. Closing a group there does.

## Decided

By the orchestrator, 2026-12-24:

- **At a logout, restart or shutdown on a Mac** it asks about unsaved pages, and not about a
  download alone.
- **A paused download counts** as one a quit would lose, as it comes back as failed.
- **Linux's shutdown stays as it is:** SIGTERM quits at once, with no question.

## Seen at a logout

With the app before this, 2026-12-24, macOS 26.6, a page with typed text open: at
a logout, a restart and a shutdown the app quit at once and the text was lost; the tab and its
cookie came back, and there was no crash. Frozen, it was given 45 seconds. While macOS's own question
about reopening windows after a crash is up, AppKit refuses a logout for the app.

With this in, in the same macOS VM: Quit lets a logout, a restart and a shutdown go on by themselves; Stay,
and no answer in 40 seconds, stop each of them, and the Mac stays as it is, also when the app quits
later; saved after Stay, a second logout goes through. With nothing unsaved, or one hung page, the
app is gone in 2 seconds; a hung page beside unsaved text doesn't hold the question up. After macOS's
own "interrupted logout" the first press on ours only brings the window to the front (todo.md). Pages in
other windows take typing while macOS waits. Try Again in macOS's dialog asks anew, and the question
that was still up goes.

## Tests

`core/app/leaving_test.go`, with the mock engine's pages given unsaved work (`unsaved`, fired as
the mock's other page events are): each way to quit with nothing to lose and with unsaved pages,
Stay, the other answer, a stale answer, a page that never answers, one window of two, several
tabs, a phone's group, a download, another profile's copy, and a workspace. The shell contract's
rule 40. In the real app `drive_first_app.py leave`: the red button, Cmd+Q and the Dock's Quit with
a page that has unsaved work, a page that hangs, and one window of two.
Its `relaunch`, a packed Mac app's: an update asks about another profile's page, Stay keeps every
copy, and Relaunch goes on though a page there hangs.
