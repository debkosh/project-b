# Moving from Arc

A proposal, 2026-12-23, not agreed yet. The owner asked for it that day. Arc for Mac and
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
| Favorites, one set per Arc profile | Curve's Favorites, in each Space of that profile; both hold 12 | there, per Space |
| Pinned tab, with the name given to it | a pin | there |
| Folder of pinned tabs, folders inside | a folder of pins | **missing**: a pin is in no folder |
| Open tab | a tab that loads when first shown | there, as a restored session's |
| Split view | its tabs, one after another | |
| Easels, Notes, Boosts, archived tabs | not brought; the wizard says how many rows were left out | |
| Spaces of one Arc profile share sign-ins | each workspace has its own | **differs**, question 1 |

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

## Questions for the owner

1. **Should Spaces that shared sign-ins in Arc share them here?** In Arc, five Spaces on one
   profile mean one Google sign-in. Here it would be five, as "a tab in one workspace shares
   no cookies" with another was decided on 2026-11-14. Recommended: yes for Spaces brought
   from one Arc profile; workspaces made here stay apart. From reading the code it looks like
   mostly Go's work, a workspace naming the storage it uses; not proved.
2. **Folders of pinned tabs, with folders inside?** Recommended: yes, in Curve and Standard.
   Without them a pinned folder comes over as a flat list, and Arc people live in theirs.
3. **Bring the open tabs too?** Recommended: yes, ticked, asleep until pressed.

Decided without asking unless he objects: no emoji yet, Favorites copied to each Space.

## Building it

1. The reader. Built.
2. Pins in folders (`core/pins`), drawn by Curve and Standard.
3. A workspace that can use another's storage, if question 1 is yes.
4. Bringing it over (`core/app/imports.go`), the wizard's Spaces row, the welcome's changes.
5. `Arc Data Export.md` in Settings' From a file.

Checking it on a real Arc's file, his with his yes or a volunteer's, comes before release.
