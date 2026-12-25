# Split view and tab dragging

Status, 2026-12-23: Go's model, its messages and the session are built, and Curve and Standard
draw splits from it (`shell/src/sdk/splits.js`), each split one row in their lists of tabs. The
engine's resize is written, not yet run. The handle on a page and the drag are written, but for drops on
a Space, pins and their folders.

The owner, 2026-12-23: "We should be able to drag a tab into another to plit it.. in standard
and curve both... Can since we can easily support multiple splits we should do that too".

## What there is today

- **Curve** has splits: up to four tabs, side by side, several splits in a window. They are
  the shell's own window data, so a restart, a closed window or a change of shell loses them.
- **Terminal** has panes beside, above and below each other, to any depth, as a tree
  (`tmshell/panes.js`). A Terminal window is a tab group; its tree is the shell's own data,
  lost the same way.
- **Standard** has no splits. It does have dragging: a tab's row reorders the list, joins or
  leaves a group by where it lands, and let go outside the window it gets a window of its own
  (`pbshell/drag.js`, the browser's own drag and drop).
- **Curve** has no dragging of tabs.

## Where a split lives: in Go, beside the groups

A split is a thing of a window, as a tab group is: `core/tabs/splits.go`, sent to every shell
as `splits` in the snapshot and in `tabs`, and kept in `session.json`. So Standard and Curve
draw one model, a split survives a restart, Reopen Closed Window and a change of shell, and
the rules below are written and tested once.

```
split  {id, root}
node   {tab}  or  {dir: "row" | "column", parts: [node...], sizes: [share...]}
```

The tree is Terminal's. Its rules (insert, prune, who takes a closed pane's room) move from
JavaScript to Go.

**It is not a tab group.** A tab in a folder can be in a split, and Curve does that today, so
one thing can't be both. Chromium keeps them apart too (`components/tabs/public`,
`split_tab_collection.h`). Its own model isn't one to use: two tabs only, one ratio, and it
belongs to Chrome's tab strip, which this app doesn't have.

**Rules Go keeps**

- A tab is in one split at most. A split has two tabs or more; one left with a single tab ends.
- A split's tabs are in one window, one workspace, and one group or none. They are next to
  each other in the window's order, in the order they lie on screen, so Cmd+1 to 9 and the
  next and previous tab keys follow what is seen.
- A pinned tab is in no split. Pinning a tab takes it out.
- One of our pages, such as Settings, can be in a split that is in no group.
- A tab dropped into a split comes to the split's place in the order.
- A split moves as one in the order (`moveSplit`) and into or out of a group. One tab moved
  out of it leaves the rest.
- Go puts a split's tabs back together after every change of the list, so a new tab, or one a
  link opens, never lands between them: it comes after.
- Closing a tab gives its room to the pane beside it, which becomes active if it was.
- The active tab says which split shows. A window can have any number of splits.

**Messages:** `splitTab`, `swapInSplit`, `newTab` with `splitWith`, `sizeSplit`, `unsplitTab`, `endSplit` and
`moveSplit`, in [shells.md](shells.md). A kept split loads all its tabs as it first shows.

**What stays the shell's:** gaps, title bars, the drop marks, and whether there is room. Go
doesn't know the panes' pixels, so the smallest pane (240 by 160, as Terminal has it) and the
drop areas' geometry are one shared file in `shell/src/sdk`. That size replaces Curve's limit
of four.

**Terminal** can move onto this later and drop most of `panes.js`. That changes the owner's
decision of 2026-11-14 that its splits are tab groups, so it stays as it is (the orchestrator, 2026-12-23).

## What the engine needs

Read from the code; nothing has been run yet.

| | Panes above and below | To do |
|---|---|---|
| Layout, Go to engine | Yes: any number of tabs, each with its rectangle | Nothing |
| Mac | Yes, as Terminal uses | A window's live resize: every page grows by the whole change, right for one page, so panes overlap until the shell's next layout. Scale each instead. `SetPages` in `window_mac.mm` says so itself |
| Linux | Yes | The same, in `Relayout` in `window_linux.cc` |
| Android | **No: one page.** `window_android.cc` shows the first tab listed | Out of the first version. Standard on a tablet shows the active tab alone, and offers no split |

Presses need nothing: a press in a page already makes its tab active.

**Dragging a tab over a page.** With pointer events the shell keeps the pointer from the press
until it is let go, over the pages too: Chromium's Mac view keeps a drag that began in it
(`shouldIgnoreMouseEvent`), and dividers already work so. With the browser's own drag and
drop, which Standard uses now, the page under the pointer may be offered the drag instead of
the shell. So dragging moves to pointer events. To check in a spike, on Mac and Linux.

## Dragging

One drag for both shells, `shell/src/ui/tabDrag.js`, marks and all, on pointer events.

**No library.** `@dnd-kit/dom` 0.5.4 (MIT) was the pick, and read against what is needed it
doesn't fit: it holds the pointer by the row pressed, which goes as a rested tab opens and the
list is drawn anew; its picture in hand, marks, announcements and collisions would all be turned
off for ours; and at 95 KB it would have to load on the first drag. What was left of it was
scrolling a list at its ends. `@atlaskit/pragmatic-drag-and-drop` is on the browser's own drag
and drop, and `sortablejs` and `svelte-dnd-action` only sort lists.

**The flow** is the owner's, 2026-12-23: "We need to support drag into the page only... They
drap hover over a tab and that makes that tab active then they drop inside the page where we
should overlay boxes where the splita would drop". So the list makes no splits. Resting on a tab
for 600 ms makes it active; over a page, boxes show where the split would land, each pane having
its own. Cancelled, or with a drop that does nothing, the tab active before is active again.

He agreed the pictures the same day ("Yes a is good"): one row a split in the list, with a small
drawing of how it lies. The left and right boxes are 30% of a pane's width, above and below share
the middle; a side is offered only where both halves keep 240 by 160. They are outlines on one
veil over the page, and under the pointer there is only the half the tab takes, the words beside the
tab saying which (ux, 2026-12-24). The active page has the
accent ring, no title bars.

**What a drop does**

| Let go on | Does | Standard | Curve |
|---|---|---|---|
| A page's left, right, top or bottom | Splits that pane that way | new | new |
| Between two rows | Reorders | has it | new |
| A folder or group | Joins it | by its neighbours only | new |
| A Space, or a page in another workspace | Opens again there, see below | new | new |
| Outside the window | A window of its own | has it | new |
| Among the pins | Pins it there | new | new |
| A pin, among the tabs | Unpins its tab there; with no tab open, nothing | new | new |

**Moving a tab between Spaces is not only a drag.** A workspace has its own cookies and storage
and the engine fixes it when a tab is made. So the address has to open in a new tab there and
the old one close: signed out if that Space isn't signed in, and with its history and anything
typed lost. The drop is allowed and the tab in hand says "Reopen in Work" (the orchestrator and
ux, 2026-12-23; the owner may overrule it). It asks first only if something typed would be lost,
and the old tab goes to Recently Closed, which keeps its address and title but not its history.

Workspaces that share their storage, as those brought from one Arc profile do, are the exception:
the tab moves as it is, with no reload. Go decides when the drop arrives (`Workspaces.StorageOf`),
and the shell's tab in hand says "Reopen in Work" only where the target's `sharesWith` doesn't
list the tab's workspace, and "Move to Work" there.

In Curve the drop is on a Space's dot, which has the ring a folder has. Dots are small, so each
takes the whole height of the sidebar's foot and half the gap to the next. The tab goes to the
Space behind the one in view, which stays; the dot of its own Space does nothing. A pin or a
folder goes last there with its open tabs, "Move to Work" in words. The menus of a tab, a pin and
a folder have the same, in the same words (`shell/src/sdk/toWorkspace.js`). Go does it:
`tabToWorkspace` {id, workspace}, and `movePin` with a `workspace` (`core/tabs/toworkspace.go`).
Reopen Closed Tab brings the old tab back in its own Space, which is how to undo a slip.

**A page with unsaved work is asked about first** (with ux, 2026-12-25), by
[leave-site.md](leave-site.md)'s one question, and only then does anything move: Stay means
nothing happened, for a pin and a whole folder too. "Reopen in Work?" with Stay and Reopen for a
tab, "Move to Work?" with Stay and Move for a pin or a folder, whose pages are listed. Stay has the
keyboard and Escape is Stay; after it the first page named shows. Spaces that share their storage
ask nothing, as nothing reloads. A long name is cut in the title.

Later (ux, 2026-12-25): resting on a dot for 600 ms shows that Space, for a drop at a place of
one's choosing, Escape going back; in Standard, resting on the workspace button opens its menu,
whose names take a drop. A whole split on a dot does nothing.

Pins and their folders drag with the same code. A drop sends `movePin` {pin, folder, before}, or
`pinTab` {id, folder, before} for an open tab dropped among the pins; Go refuses what can't be.
Their rows carry `data-pin` and `data-pin-folder`, in Go's order, a folder's right after it, and an
open empty folder's "Empty" row `data-pin-empty`, a drop on it going into that folder. A closed
folder's active tab still shows under it, and may be in a folder deeper down, so a drop beside it
goes by the pin's own folder, not by the row above. A folder's last row goes by thirds: above it,
below it and still in the folder, and after the folder, as is the space under the last pin. The line
says which, further left after the folder, and holds its place for 3 pixels past an edge; at the end of the list no other place would be (`pinPlace` in `shell/src/sdk/pins.js`). The words go with it, "Add to
Trips" or "Move here" (ux, 2026-12-25). The strip shows no folders, and a drop there goes by the
folder of the pin it is beside. A pin goes in no page, so no boxes come up for it.

**The handle** (ux's picture 5) comes up where the pointer rests on the middle of a page's top
edge: a card to drag the page by, Take Out of Split and Close Tab. The page gets every pointer
event over it, so the shell can't see the pointer near that edge; it keeps a strip there, 92 by 6
pixels, which is all the page loses, and the card's own room while it is open
(`shell/src/ui/splitHandle.js`, the same in both shells).

**Without a drag**, a tab's menu makes and ends splits: Open in Split puts it beside the active
page, right of it, or under it where it is too narrow, and isn't there with no room; Take Out of
Split and Separate All undo it. Curve has Add to Split and its keys too. Move in Split, first of
them, moves the page a step: Left, Right, Up or Down. It changes places with the page that way
(`swapInSplit`), or, with none that way or the other, as Down for one of two side by side, goes to
that side of the page next to it, where there is room. Of several, the one sharing the longest edge,
then the upper, then the left. The end the page is at isn't offered. The page stays active, and a screen reader hears
"Moved left" (ux, 2026-12-24).

## Order of work

1. Go's model, its messages, the session and tests. Done.
2. The engine's live resize on Mac and Linux. Done.
3. Curve on Go's splits, splits in Standard, and dragging tabs into a page in both. Done.
4. Dragging pinned tabs and their folders, then onto another Space. Done.

Android's panes, Terminal's move and dragging into another window come after, if wanted.
