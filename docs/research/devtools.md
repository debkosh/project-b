# Developer tools: how they would work, 2026-12-26

The window (step 1) was built on 2026-12-26: [devtools.md](../devtools.md). The rest is as it was
written before it. The owner: "ask a session to first explain to me how devtools would work.. would we use
chromiums devtools or there is some simple way to get started".

**Short answer:** Chromium's own, and the Mac app already carries them. What is missing is a window.
Until there is one, another Chromium browser's inspect page works on a Mac today.

## What there is

Developer tools are two halves with a set of messages between them.

- **The half inside the browser** reads and changes a page. Content has it, and ours answers for our
  tabs and windows (`engine/browser/devtools.cc`, `devtools_session.cc`). ChromeDriver and our own
  tests drive the app through it ([devtools.md](../devtools.md)).
- **The screens** (Elements, Console, Network, Sources) are a web app, Chromium's
  `devtools-frontend`, BSD licensed. The Mac app packs them (`engine/paks.gni`), 4.7 MB of the 7 MB
  `project_b.pak`. Nothing shows them. The desktop list has them, so Linux packs them too; Android
  leaves them out.

Missing: a window that shows the screens, the code between them and a tab, a menu row and a key.
Android has neither the screens nor a way in: `devtools.cc` is built for the desktop only.

Writing screens of our own isn't worth it. They would be a second product, and always behind.

## Today, with another browser

Tried on the published 0.3.20-dev.202612260251 on a Mac, with a throwaway profile and Chrome for
Testing 155 as the other browser, headless, 2026-12-26:

1. Settings, Flags, Remote debugging port: 9222, then Relaunch.
2. In the other browser, `chrome://inspect`. It looks at `localhost:9222` by itself; another port is added
   under Configure.
3. Each tab is listed. **inspect** opens the full developer tools on it.

- Ran: the port opens by the command line and by the saved flag; the inspect page lists the tabs; both
  its links show the page's elements. **inspect** used the screens Google serves for our exact Chromium,
  so it needs the network. **inspect fallback** used the older browser's own, and worked too.
- Not run: the row in Settings by hand (its saved value was written for it, with port 9333), and any other browser. Edge and Brave should be the same.
- The list also shows the app's own window, as `chrome://shell/…`, and a row with
  no name, not looked into.

**What the port opens up.** It is off in every published build. When on, it listens on 127.0.0.1 alone
(checked with `lsof`), so nothing on the network reaches it. Any program on the computer can, and
nobody is asked: it can read every tab, take its sign-ins (the try read an `HttpOnly` cookie) and act
as the person. A website can't: the try's page could neither read the list nor open the socket, and a
made-up host name was refused. It stays on through restarts until the flag is cleared. So: for a
test profile, and off again after. The flag's own words say so.

Chromium has a mode that asks about each connection (`kWithApprovalOnly`). It answers no list of tabs,
so the inspect page's list wouldn't work with it.

**The phone over USB: not today**, from the code; no phone was tried. Chrome looks for a socket whose
name ends in `_devtools_remote`, and our app opens none. It is small to add: Chrome's
`chrome/browser/android/devtools_server.cc` is 189 lines, and content's `CanUserConnectToDevTools`
lets in only Android's own debugging user, root and the app itself. A person then needs USB debugging on, and
this computer allowed on the phone. The other browser brings the screens, so the phone's download
doesn't grow. A switch in Settings would turn it on, off at first, since saved flags don't reach
content on Android ([flags.md](../flags.md)).

## The steps, smallest first

Lines are guesses from Chromium's own files, not measured.

| Step | What a person gets | Size | Download | At each Chromium upgrade |
|---|---|---|---|---|
| 1. A window of its own | Developer Tools, Cmd+Option+I, for the tab in front | Small to medium: about 700 lines in the engine, and an action in Go. content_shell's is 520 (`shell_devtools_*.cc`) | none on Mac | compare content_shell's file with ours; one test opens it and reads a page |
| 2. Inspect in the page's menu | Right-click a thing, and the tools open on it | Very small once 1 is there: content has `InspectElement(x, y)` | none | none |
| 3. The phone over USB | A Mac's Chrome inspects a page on the phone | Small: about 150 lines and a switch | none | almost none |
| 4. Docked beside the page | Page and tools in one window, and phone sizes to try a page at | Medium: every shell places it | none | the messages for docking |
| 5. Extensions' own panels | React Developer Tools works | Medium to large: content_shell does part (`registerExtensionsAPI`); the rest is in `chrome/`, which we don't build | very little | the most: our copy follows Chrome's |

- **No patch to Chromium** for any of them, from reading. Step 1 uses content's public
  `DevToolsFrontendHost` and `DevToolsAgentHost`.
- **The screens come with the engine**, so they always match it. The messages between them and us are
  plain names, which the compiler doesn't check; so the test in step 1 is what tells us.
- **Docked** has two forms. As a pane beside the page, it can reuse how shells place split tabs. The
  phone sizes are offered only when the screens think they are docked (`can_dock`), and then the
  screens say where the page goes. Try both before choosing.
- content_shell loads the screens through the debugging port. Ours shouldn't open one: they load from
  the app's own file, at `devtools://`, as Chrome's do.
- Not in the first window: saving edits to files on disk, settings kept between openings, and
  Chrome's AI help, which needs Google's services.

## Fit with the shells

- **A window of its own is the same for every shell**: the engine draws it, and no shell knows of it
  but for the menu row, which Go already gives them all.
- **Docked is each shell's to place**, by the `layout` message, as a split is. A shell that doesn't
  take part keeps the window.
- On a phone there is no window: only step 3.

## Safety

- **The window needs no port.** The app connects the two halves inside itself, so no other program
  gains a way in.
- **Only the screens we packed** get the connection, never a page from the network, and `devtools://`
  stays closed to tabs, sites and extensions. Its window goes nowhere else: a link in it opens as a tab.
- **Only a person opens it.** No site and no extension can.
- **It looks at tabs, not at the app's own pages** (the shell, Settings), which can do more than a site.
- **Extensions' panels** (step 5) get only the tab they are open on, and never our pages or another
  extension's. That is Chrome's rule, and part of why the step is larger.
- Someone tricked into pasting code into the Console is an old attack; the screens warn of it already.
- A tab with the tools open doesn't go to sleep; that is built (`tab_sleep.cc`).

## Recommended

Steps 1 and 2 together, on the Mac: that is what people mean by developer tools, with no port. Then
the phone, then docked. Panels only if React's are wanted.

First: the window alone, tried in one engine build on a branch, to prove the packed screens load at
`devtools://` and show a tab. Before it, ux says where the row and the key go. Until then the flag
does the job.
