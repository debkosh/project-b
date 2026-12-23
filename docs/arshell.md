# Curve: a shell to choose

`arshell`, built 2026-11-14 from the spec in `project-b-research/arc-shell/spec.md`, under its
section 0, the owner's decisions of that day. Arc gave the look; the behaviour is ours and
kept simple. Nothing of Arc's name, icons or assets is used.

## What it is

- **One sidebar on the left, the page a card in the frame.** The frame is one flat, soft
  tint of the Space's colour (`tokens.js`), the page inset 8px with 8px corners, a hairline round
  it. Radii are 4, 6 and 8. Light, dark or the system's, from the one theme pref.
- **The sidebar, top to bottom:** the window's buttons, Hide Sidebar, Back, Forward,
  Reload; the address (a button that opens the Command Bar on it) and Copy Address; the
  Space's Favorites; the Space's name and its menu; its pinned tabs; New Tab, which stays at the top of the list as it scrolls; its tabs,
  with folders and splits among them; at the foot the extensions, a dot per Space, New
  Space and Settings.
- **The Command Bar** finds open tabs in every Space, actions by name (a leading `/` lists
  only them, with their keys), the history, and the address or search typed. Opened on the
  address (Cmd+L, the address button, a new empty tab) Enter takes the active tab there;
  opened empty (Open Command Bar) it opens a new tab in the Space. Cmd+Enter opens it in a
  split beside the active tab. It covers the page, not the sidebar. Tab and Shift+Tab choose as
  the down and up arrows do, and the keyboard stays in the field. Cmd+W closes the tab and a bar
  opened on its address; with the bar for a new tab it closes the bar alone. A bar opened on an
  address closes when another tab becomes the active one.

## The model

- **A Space is a workspace, one to one,** with its colour, Main among them. **The Space
  shown is the active tab's**: there is no
  separate "current Space", so Go and the shell can't disagree. Showing a Space activates
  the tab it showed last, or opens a tab in it when it has none.
- **A tab is a tab.** Closing closes it.
- **Favorites** are saved addresses, per Space, up to 12. A press switches to the Space's
  tab at that address (or on that site), else opens it in a new tab.
- **Pinned tabs are Go's pins** ([windows.md](windows.md#pinned-tabs)), a Space's those of
  its workspace, drawn at the top of the Space above New Tab. Pin Tab and Unpin Tab are
  Go's `tab.pin`, in a tab's menu too. Closing a pinned tab closes it and keeps the pin,
  which shows as a row in full ink, a place whether open or not, until a press opens it; its
  menu and its Unpin button remove it. A pinned tab is in no split.
- **A tab, pin or Favorite with no icon has its site's first letter,** from the address as in the
  standard shell, so a site has one letter whatever its page is called. An empty tab and our own
  pages have their name's.
- **Pinned tabs go in folders,** and folders in folders, with a plain folder icon and 20px in
  for each level, 8 past the third. A pin's menu has Rename, New Folder with This and Move to
  Folder; a folder's Rename, New Folder Inside and Remove Folder. A new one is named in place.
- **Folders of open tabs are Go's tab groups** (`docs/groups.md`), drawn as a coloured folder where the
  group's first tab is; a press folds it, and a folded folder still shows its active tab.
  From a tab's menu: Add to New Folder, New Tab in Folder, Move to a folder, Remove from
  Folder; from the folder's: rename and colour, Ungroup, Close Folder.
- **Split view** is Go's splits ([split-view.md](split-view.md)): tabs of a Space shown
  together, beside, above and below each other, 8px apart, each a card, the active one ringed
  in the accent. One is made or added to by Add to Split View (the tab last shown), a tab's
  menu, or Cmd+Enter in the Command Bar: right of the active page, under it where it is too
  narrow. The gaps drag to resize, no page under 240 by 160. A press in a page makes it the
  active tab, as Go does by itself. Separate Split View ends it. In the sidebar a split
  is one row with a small drawing of how it lies: two tabs keep their names, and from three
  the active one does and the rest are icons, then how many more.

## Where its data lives

- **For the profile (new in Go, `core/shelldata`):** Favorites, per Space. A shell saves
  any JSON for the whole profile with `saveProfileData`; Go writes it to `shells/<id>.json`
  in the profile folder and sends it to the shell in every window, and it is in every
  snapshot as `profileData`. Go never reads it. It survives a restart, a closed window and
  a switch to another shell and back. The smallest design that does: one message, one file
  per shell, no Curve concept in Go. It names addresses, never tab ids, which last only as
  long as a tab.
- **For the window (`saveData`, in memory):** the sidebar's width and whether it shows, the
  tab each Space showed last.
- **Go's:** the pins, and which tab is open for each. Curve kept its pins in its own data
  before they were Go's; those are not carried over.

## Go changes it brought

It uses what Go already gives every shell: the workspace messages (`createWorkspace`,
`editWorkspace`), the tab groups, and `newTab` with `text`. New with it:

- `profileData` and `saveProfileData`, above.
- The snapshot's `actions`: every action that can run, `{id, title}`, for the Command Bar.
- Curve's own actions in the registry, under View, Curve in the menu, with keys in every
  keymap where they are free: Show or Hide Sidebar Cmd+S, Copy Address Shift+Cmd+C, Space
  1 to 9 Ctrl+1..9, Add to Split View Ctrl+Shift+=, Separate Split View Ctrl+Shift+-.
- **An `arshell` keymap template,** called Curve, chosen in Settings, Keyboard like any other; the keymap
  and the shell stay separate prefs. Over Project B's keys it gives Cmd+T to Open Command
  Bar, and Option+Cmd+Left and Right to the previous and next
  Space. With another keymap, Cmd+T opens a new empty tab, which opens the Command Bar.

## Left out, on purpose

Archive, auto-archive, Clear, Peek, the little window, a gradient or grain, 12px radii,
pinned tabs that reset to their address, the media card, and dragging (between Spaces,
onto folders, to reorder or to split: parked in `todo.md`). The sidebar hidden is a slim
bar on top, not a sidebar that slides in on hover.
