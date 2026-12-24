# Moving from Arc

Agreed 2026-12-23, being built. The owner asked for it that day. Arc for Mac and
Windows was switched off on 22 December 2026, so people are choosing their next browser now.

**In one line:** the welcome asks which browser you come from; say Arc, and your Spaces, with
their Favorites, pinned tabs, folders and open tabs, are here in Curve.

## What is left of Arc

- Its makers' farewell page (arc.net/#farewell, read 2026-12-24) says "Arc is no longer
  available" on macOS and Windows, since 22 December 2026, and that data stored on the device
  stays there. An installed Arc still opens, to a signed-out screen, where Export Data works.
  We read files, so Arc needn't open.
- Arc's import already brings history, passwords and extensions, as any Chromium browser's.
- The sidebar is one file, `StorableSidebar.json`, for all of Arc's profiles. It is
  undocumented. `browserdata` reads it (`Profile.Sidebar`, built). **No real Arc's file has been
  tried.** The reader follows the layouts others published from theirs, and its tests' files are
  made up.
- Arc's own Export Data made `Arc Data Export.md`: a heading per Space and folder, addresses
  with no titles. Someone who removed Arc may have only that ("Arc's export", below).

## What becomes what

| In Arc | Here | Today |
|---|---|---|
| Space: name, colour | a workspace, which Curve calls a Space | there |
| Space's emoji | nothing | no icon on a workspace |
| Favorites, one set per Arc profile | Curve's Favorites, in each Space of that profile; ours hold 12, and any more come as pins | there, per Space |
| Pinned tab, with the name given to it | a pin | there |
| Folder of pinned tabs, folders inside | a folder of pins | there |
| Open tab | a tab that loads when first shown | there, as a restored session's |
| Split view, a group of open tabs (Tidy Tabs) | its tabs, one after another | |
| Easels, Notes, Arc's own pages | not brought; the wizard says how many | |
| Boosts, archived tabs | not brought | |
| Spaces of one Arc profile share sign-ins | they share them here too | there |

Cookies don't come over, so everyone signs in again once.

## The first run

1. **Which browser do you come from?** heads the step that is there now, Bring your things
   over: the browsers found, with their logos, and I'm new here.
2. Arc's profile lists **Spaces** first among what to bring, ticked, with their names and how
   many Favorites, pinned and open tabs; then history, passwords and extensions, the last
   unticked, as it installs other people's code.
3. **Pick your style** opens on Curve, with Curve's keys, for someone who brought Spaces. They
   can change both. Curve's keys go with it: another style has Project B's, as Curve's ⌘T is
   its command bar's, which no other shell has; back on Curve, they come back.
4. **How you work** leaves out the starter workspaces, as theirs have come. Its picture is
   Curve, with their Spaces' names and colours, and New tab is first among the keys.
5. Start browsing opens on their first Space.

Settings' Import offers the same Spaces choice, and changes neither shell nor keys.

## A sidebar we can't read

The format is undocumented, so Arc may have written something the reader doesn't know.

- **Broken, or not built as we expect:** it doesn't parse, a list is missing, a row it names
  isn't there or is of no kind, or no tab has an address. Nothing comes over. The profile's
  page says so and offers the rest; one that turned so after it was listed ends its step with
  "Spaces didn't come" and why.
- **Sound, with an item of a kind we don't know,** or a tab with no web address: that item
  stays, with what is in it, and everything else comes over. The page says how many stay,
  before the import and after it, together with the Easels, Notes and Arc's own pages.

What could be either is taken as broken.

## Arc's export

Settings' Import takes `Arc Data Export.md`, under From a file. No sample of a real one is
public. The format is as the Cra browser's author measured it on Arc 1.176.1, on 4 December
2026 (github.com/crabrowser/cra, `ArcDataExport.swift`), and `browserdata/arc_export.go` has it.
A file that differs from it anywhere brings nothing, and the page says so.

It says less than Arc's own files, so it is for someone who no longer has those:

- Favorites, pinned tabs in no folder and open tabs are one list. They all come as pinned
  tabs, before the folders.
- It has no titles, so a pin is named by its address until its page is first opened.
- It has no colours, so each Space takes the next of ours. It doesn't say which Spaces shared
  an Arc profile, so each has its own sign-ins.
- A Space is known again by its name in the file.

## Importing twice

A Space goes into the workspace it came to before, by Arc's own id for it, whatever either
is called now; one of another profile, or a workspace made here, is never taken for it. A pin or Favorite whose address
is there already isn't added again, nor is an open tab. On a new profile the first Space takes
Main's place, as the first starter workspace does.

## Decided

By the owner, 2026-12-23, through the orchestrator:

- **Spaces brought from one Arc profile share sign-ins here.** Every other workspace keeps
  its own, as decided on 2026-11-14. He knows that signing out of a site, or clearing its
  data, in one shared Space does it in the others.
- **Pinned tabs can go in folders,** with folders inside folders, in Curve and Standard.
- **Open tabs come too,** asleep until opened (the orchestrator's call).

- **The pages as drawn,** 2026-12-23: the first question, what to bring, what came, and Curve
  after the move.

By ux, 2026-12-23: a pin is a place, so it keeps its full ink whether or not it is open; only
an open tab not loaded has the sleeping look. No emoji on a Space yet.

## Building it

1. The reader. Built.
2. Pins in folders (`core/pins`), drawn by Curve and Standard. Built, but for dragging.
3. A workspace that can use another's storage. Built ([workspaces.md](workspaces.md)).
4. Bringing it over: `core/app/import_spaces.go`, the wizard's Spaces row and the welcome's changes. Built.
5. `Arc Data Export.md` in Settings' From a file (`browserdata/arc_export.go`). Built.

A Stable may have the import with no real Arc's file tried, of either kind (the owner,
2026-12-24; he never used Arc, so there is none of his). So a file it can't read brings nothing
and says so, what has no place here is left out and counted, and the release notes call the
import new. A real file that comes later is run then. `tools/drive_first_app.py arc` runs it all
in the real Mac app on made-up ones.
