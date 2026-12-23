# Split view and tab dragging

Status: a proposal, 2026-12-23. Nothing here is built. The look is being drawn separately.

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
- A split moves as one: in the order, into a group, to another workspace or window. Dragging
  one tab out of it leaves the rest.
- Closing a tab gives its room to the pane beside it, which becomes active if it was.
- The active tab says which split shows. A window can have any number of splits.

**Messages** (names to settle): `splitTab {id, with, side}`, `side` being left, right, top or
bottom; `newTab` with `splitWith` and `side`; `sizeSplit {split, root}` once a divider is let
go; `unsplitTab {id}`; `endSplit {split}`.

**What stays the shell's:** gaps, title bars, the drop marks, and whether there is room. Go
doesn't know the panes' pixels, so the smallest pane (240 by 160, as Terminal has it) and the
drop areas' geometry are one shared file in `shell/src/sdk`. That size replaces Curve's limit
of four.

**Terminal** can move onto this later and drop most of `panes.js`. That changes the owner's
decision of 2026-11-14 that its splits are tab groups, so it waits for his word.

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

One drag for both shells: `shell/src/sdk`, on a library, with each shell drawing its marks.

**Library: `@dnd-kit/dom` 0.5.4** (MIT, updated 2026-12-18), with its Vue and Svelte adapters.
It is pointer based, works from the keyboard, and handles several lists. It is before 1.0, so
the version is pinned. A spike checks it under our pages' strict content policy. The others:

- `@atlaskit/pragmatic-drag-and-drop`: well kept, but on the browser's own drag and drop.
- `sortablejs`, `svelte-dnd-action`: sorting lists; no drop onto the sides of a page.

**What a drop does**

| Let go on | Does | Standard | Curve |
|---|---|---|---|
| A page's left, right, top or bottom | Splits that pane that way | new | new |
| The middle of a tab's row | Splits with that tab, side by side | new | new |
| Between two rows | Reorders | has it | new |
| A folder or group | Joins it | by its neighbours only | new |
| A Space | Moves there | not planned | new, see below |
| Outside the window | A window of its own | has it | new |

**Moving a tab between Spaces is not only a drag.** A workspace has its own cookies and storage
and the engine fixes it when a tab is made. So the address has to open in a new tab there and
the old one close: signed out if that Space isn't signed in, and with its history and anything
typed lost.

Workspaces that share their storage, as those brought from one Arc profile do, are the exception:
the tab moves as it is, with no reload. Go decides when the drop arrives (`Workspaces.StorageOf`),
and the shell's tab in hand says "Reopen in Work" only where the target's `sharesWith` doesn't
list the tab's workspace. Both come with the branch `arc-import`.

The drag library loads on the first drag, not at the start: it is 95 KB of script. The first drag
must not be lost or late for it, so a test holds the library back and checks that a drag begun
meanwhile still picks the tab up where the pointer is by then, and that one let go before it
arrives does nothing.

Pins and their folders drag with the same code. A drop sends `movePin` {pin, folder, before}, or
`pinTab` {id, folder, before} for an open tab dropped among the pins; Go refuses what can't be.
Their rows carry `data-pin` and `data-pin-folder`, in Go's order, a folder's right after it. Two
rows need care: an open empty folder's "Empty" row has neither, and a drop on it goes into that
folder; a closed folder's active tab still shows under it, and may be in a folder deeper down,
so a drop beside it goes by the pin's own folder, not by the row above. These come with the
branch `pin-folders`.

## Order of work

1. Go's model, its messages, the session, the mock and tests. No look needed.
2. The engine's live resize on Mac and Linux, and the drag spike.
3. Curve moves to Go's splits, with nothing new to see.
4. Once the look is agreed: splits in Standard, then dragging in both.

Android's panes, Terminal's move and dragging into another window come after, if wanted.
