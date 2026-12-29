# Documents

A downloaded PDF opens in a tab here, in a viewer of its own. A PDF is a file nobody vouches for, and
the code that reads one is large, so everything here is built as if the file had taken the viewer
over: what it could then do is what matters, not whether it can.

## What holds it

The tab's one page is the viewer, and the app is its host. There is no page of ours around it. The
walls are the engine's (`engine/browser/documents.cc`), and none is in the page:

1. **No network.** The page is served with `Connection-Allowlist: ()`. The browser and the network process hold
   every request and connection of its to that list, WebRTC's too. As the page first speaks, the
   engine asks Chromium whether the empty list is in force. If it isn't, Go never hears from the page,
   so no file is given, and the tab says the file can't be shown.
2. **No origin**, by `Content-Security-Policy: sandbox allow-scripts`: no cookies or storage of any site,
   no windows, no downloads.
3. **A process and a storage of its own**, in memory, for each document. The process goes with
   the tab; the empty storage stays until the app quits, as Chromium drops none before.
4. **Nowhere to go.** Every navigation is stopped but the one the app starts, a reload and one to
   another app's link and an empty page among them, and the file stays on the screen. A link pressed with a key held, which asks for a new tab with no
   window opened, gets none.
5. **Nothing of the browser's answers it**: no printing, page scripts, file picker, permissions, full
   screen, tab icon or extension messages (`documents::Is`, asked by the frame's storage, wherever a page may
   ask for something). A new thing a page may ask the browser for needs the same line. The menu on a right
   click has no link or picture of the file's to open.
6. **Messages are the one way out**, and Go takes each as the file's own words (`core/documents`). The page can
   read its one file, in pieces of 8 MB at most, and the viewer's own parts by name, twice over for
   each load, so that asking without end fills no memory. A link counts only once for each real press on the
   page, which the engine counts.

Extensions, sparks and the page scripts don't run in it, and extensions don't see the tab: none lists
it, no event names it, and its number, which one could guess, finds nothing (`Engine::WebTabContents`).

What stays: a link the person agrees to open carries what its address says; the page can draw
anything inside its tab; and a fault in Chromium's own browser, graphics or network process is
Chromium's.

## The viewer

It is a library of its own, dview, whose built files are in `core/documents/viewer`: nothing is fetched when
the app is built. They are dview's at its commit 3ca27d9. `npm ci && npm run build` there writes them to
`dist/`, with PDFium as bblanchon/pdfium-binaries builds it. The licence of everything in them, PDFium
and its libraries first, is in `core/documents/LICENSES.txt`, which the library's build writes.
The engine knows a page and
its messages, not PDFs, so another viewer that keeps to the same messages fits without a change
there. A message is JSON or bytes; one with bytes goes as two, the JSON saying `"bytes": true` first.

## The tab

`Document` marks it, `URL` is the file's address and `Title` its name, whatever the page says. It isn't in
history, isn't kept for the next start, and can't be pinned or put to sleep. The same file opened
again is another tab, with another page, and so is a duplicate. Reload loads the page afresh, also
after its process has ended.

On Android a download is a shared copy with a `content://` address, which is the tab's address too. Go
reads it through a descriptor Android opens (`oskit/open`'s `Read`). A file that can't be read goes to the
OS, as before.

## Saving

The viewer draws our buttons, Save a copy, Print… and Open in another app, which the File menu and the
phone's menu have too. Save asks the page for its file and keeps that as a new one in Downloads, "tides -
filled in.pdf" once something was filled in; the file it was opened from never changes. The page's
bytes are taken only as the one answer to a save, and only as a PDF. Open in another app opens the file
as it was opened, without what was filled in.

The page says when something filled in isn't saved. Closing the tab, reloading it, closing its window or
workspace, quitting and an update's restart then ask first, as for a web page (docs/leave-site.md), but
by that word and not the page's own handler. A hostile file can say it too, or not say it: that costs a
question, or what was filled in there, and nothing else.

## Printing

Print… asks the page to lay its pages out for paper, as pictures at 200 dots an inch, each on a sheet of its
own size, with what was filled in. Once it says they lie ready the tab prints as any page does
(docs/daily-driver.md, Printing). The system's panel gets a PDF Chromium drew from pictures. The file
itself, which the system would read with none of the walls here, isn't handed to it.

## Find

The find bar has the page look, not the engine, whose own find sees only the pages drawn at the time. The
page answers with how many matches there are and which is shown. Reload closes the bar.

## A link

A link pressed in the file asks first: "Open this link?", its host by itself, then the whole address, as an
address can carry the file's words out. One longer than 300 characters says how many more there are.
What is shown is what opens: a name and password in the address are left out, and it is all ASCII. Open
loads it in a web tab beside, and a mail address opens the mail app. The page needs a press of the
person's for each, and one question shows at a time (`askLink`, core/app/documents.go).

## The check

`tools/drive_first_app.py documents` runs code in the page as if the file had taken it over: every way
out in `tools/documents/ways.json`, counted by a server, four UDP ports, a TCP port and, for names looked up,
the engine's own net log. The same code in a web tab says the counting works. A page can't open a `data:`
address at the top of a tab, so that way's control does it in a frame; and only DevTools asks for a page's manifest here, so
the check asks through it. Two ways arrive from no page: this engine has no part that looks a name up or
connects ahead (`CreatePrescientNetworking`). The part names any other that doesn't arrive, and fails.

It presses a link with the modifier held, as no script can, has one page loop for ever and ends another's process, has our own
blocker's test list on, whose rule for every site must leave the page alone, and then
starts the app with the network wall off, where no file may reach the page.

`tools/drive_extensions.py document_beside` has an extension with access to every site ask for the tab by its
number, in every way it can, and get nothing, while the same calls work on a web tab. With uBlock Origin
Lite and Dark Reader on, the page must be as it is without them.

On a phone, `tools/drive_android.py documents` opens a PDF in both Mobile shells. No code can be run from
outside in a page there, so it doesn't try the ways out. A build made for that alone did, on Android 16
on 2026-12-29: 49 ways ran and nothing arrived, while from a web tab all but one of those that could be counted did. Names looked
up are left to the desktop's check.
