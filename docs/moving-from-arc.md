# Moving from Arc

Agreed 2026-12-23, being built. The owner asked for it that day. Arc for Mac and
Windows was switched off on 22 December 2026, so people are choosing their next browser now.

**In one line:** the welcome asks which browser you come from; say Arc, and your Spaces, with
their Favorites, pinned tabs, folders and open tabs, are here in Curve.

## What is left of Arc

- Reports say the app no longer opens. They say the files on the Mac stay; Arc's own help
  pages couldn't be read to confirm it. We read files, so Arc needn't open.
- Arc's import already brings history, passwords and extensions, as any Chromium browser's.
- The sidebar is one file, `StorableSidebar.json`, for all of Arc's profiles. It is
  undocumented. `browserdata` reads it (`Profile.Sidebar`, built, tested on made-up data
  only). **No real Arc's file has been tried.**
- Arc's own Export Data made `Arc Data Export.md`: a heading per Space and folder, addresses
  with no titles. Someone who removed Arc may have only that.

## What becomes what

| In Arc | Here | Today |
|---|---|---|
| Space: name, colour | a workspace, which Curve calls a Space | there |
| Space's emoji | nothing | no icon on a workspace |
| Favorites, one set per Arc profile | Curve's Favorites, in each Space of that profile; ours hold 12, and any more come as pins | there, per Space |
| Pinned tab, with the name given to it | a pin | there |
| Folder of pinned tabs, folders inside | a folder of pins | to build: a pin is in no folder yet |
| Open tab | a tab that loads when first shown | there, as a restored session's |
| Split view | its tabs, one after another | |
| Easels, Notes, Boosts, archived tabs | not brought; the wizard says some Arc pages stay in Arc | |
| Spaces of one Arc profile share sign-ins | each workspace has its own | to build: shared for these |

Cookies don't come over, so everyone signs in again once.

## The first run

1. **Which browser do you come from?** heads the step that is there now, Bring your things
   over: the browsers found, with their logos, and I'm new here.
2. Arc's profile lists **Spaces** first among what to bring, ticked: "3 Spaces, 42 pinned,
   18 open", then history, passwords and extensions as now.
3. **Pick your style** opens on Curve, with Curve's keys, for someone who brought Spaces. They
   can change both.
4. **How you work** leaves out the starter workspaces, as theirs have come.
5. Start browsing opens on their first Space.

Settings' Import offers the same Spaces choice, and changes neither shell nor keys.

## Importing twice

A Space goes into the workspace of its name, if there is one. A pin or Favorite whose address
is there already isn't added again, nor is an open tab. On a new profile the first Space takes
Main's place, as the first starter workspace does.

## Decided

By the owner, 2026-12-23, through the orchestrator:

- **Spaces brought from one Arc profile share sign-ins here.** Every other workspace keeps
  its own, as decided on 2026-11-14. He knows that signing out of a site, or clearing its
  data, in one shared Space does it in the others.
- **Pinned tabs can go in folders,** with folders inside folders, in Curve and Standard. The
  import may go out before them: a folder's tabs then come as pins, one after another.
- **Open tabs come too,** asleep until opened (the orchestrator's call).

By ux, 2026-12-23: a pin is a place, so it keeps its full ink whether or not it is open; only
an open tab not loaded has the sleeping look. No emoji on a Space yet.

## Building it

1. The reader. Built.
2. Pins in folders (`core/pins`), drawn by Curve and Standard.
3. A workspace that can use another's storage.
4. Bringing it over: `core/app/import_spaces.go`, built, with pins in no folder. Then the
   wizard's Spaces row and the welcome's changes.
5. `Arc Data Export.md` in Settings' From a file.

Checking it on a real Arc's file, his with his yes or a volunteer's, comes before release.
