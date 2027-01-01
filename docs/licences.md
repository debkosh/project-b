# Open source licences

Settings, About Project B, Open source licences: every part the app is made of, each with its
licence, offline, on every platform and in every shell. Sudipta asked for it on 2027-01-01,
before the next Stable; until then the app showed none, which most of these licences ask for.

## The page

`Licences.vue`, one of Settings' list pages ([settings.md](settings.md)), so Back goes to About.
Ours come first, then Chromium's, one row a part: its name, its version where it has one, and
its licence in place when pressed, as its authors wrote it. Every row is drawn, so the
browser's own Find reaches all of them; a licence's text comes from Go when its row opens. The
filter matches names. The links at the top and over Chromium's list go to our source code and
to Chromium's at the version we ship, and an open row's to that part's home.

The blocking lists and the translation models aren't on it: the app downloads them and ships
none. Their licences are beside them where they are downloaded from
([blocking.md](blocking.md#licences), [translate.md](translate.md)).

## Where the lists come from

`core/licences` holds both, each a `parts.json` and the texts it names, and answers the page.

- **Ours, `core/licences/ours/`,** is written by `tools/licences.py` and committed. What is
  shipped is read from what the build reads: `go list` for the three platforms,
  `package-lock.json` without what only the build uses, `cargo tree`, the translation library's
  `sources.json`, the document viewer's `LICENSES.txt`, and the fonts, libraries and pictures
  kept in the repo. Where a Rust crate offers the MIT licence among others, we take it under MIT.
- **Chromium's, `core/licences/chromium/credits.zip`,** is made by each build and not
  committed: Chromium's own credits page (`//components/resources:about_credits`, what Chrome
  shows at `chrome://credits`), packed by `engine/chromium_licences.py` from 5.6 MB to about
  0.9. Chromium makes it for a build with `generate_about_credits`, which all of ours set. The
  mock engine and Go's own tests have our parts alone in a checkout no build has run in.

Chromium's list is its whole tree's for the platform, as Chrome's is, so it names some parts we
don't link. Its tool can keep to what one target links (`--gn-target`), but it looks only in
`third_party` folders, and so leaves out V8 and Skia: a list too long is right, one too short isn't.

## When a dependency changes

`tools/licences.py --check`, in `tools/test.sh mock`, fails when something shipped has no licence
listed, when its version moved, when it is no longer shipped, when a font, library or picture
kept in the repo is named nowhere, and when the translation library's pins moved. Then run
`tools/licences.py` and commit `core/licences/ours`. It needs `shell/node_modules`, and the
translation library's sources as the Mac's release build fetched them. A part with no licence
file of its own stops it, to be looked at by a person.

The build stops if Chromium's credits page no longer reads as it did: a part it can't read, one
with no text, or no V8, Skia or ffmpeg. So does one where Chromium made only its
sample. The page itself is checked by
`shell/e2e/settings.cjs`, and in the real app by the `settings` part of
`tools/drive_first_app.py` and the `licences` part of `tools/drive_android.py`.
