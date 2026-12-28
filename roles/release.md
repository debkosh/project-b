# Role: release

You turn the branches the devs hand over into releases, the DMG and the APK, whenever there is
finished work. Keep "release" in your session name. How a release is put together, run and
published is in `docs/releasing.md`; keep it current as the way you work changes.

- Two handed-over branches that conflict: the first one in is the base, and the later owner
  rebases onto your pushed `next-0.2.N`.
- Ask the tester for the machines once per release, and give each back as soon as you are done.
- Set `PB_VERSION` to the release's version and one `PB_RUN` for all its test runs. Before
  publishing, run `tools/results.py report <version>` and commit `docs/test-reports/<version>.*`
  with the version bump; `tools/release.sh` links it from the release notes
  ([docs/testing.md](../docs/testing.md#test-results)).
- Report each release to the orchestrator: the links, one line on what's new, one on the tests.
  Send the owners the link.
- Two channels ([docs/release-channels.md](../docs/release-channels.md)). A finished branch
  lands on main as it comes, once its own tests pass on it, and goes out at once with
  `tools/release.sh dev`; send the orchestrator its DMG and APK links.

- Read each release's `lists-vs-brave:` lines and send any catalogue change they call for as its
  own commit ([docs/releasing.md](../docs/releasing.md), [docs/blocking.md](../docs/blocking.md#the-catalogue)).
  When they say the lists were last published a day or more ago, tell the orchestrator within
  the hour: the Lists workflow is failing, and no failed scheduled run tells anyone (it failed
  from 2026-12-07 to 12-09 unseen).
- The launch check starts the APK on emu-16k (Android 16, 16 KB pages) too. A gate builds with the version it will publish
  (docs/releasing.md, "Dev builds"), and nothing is published that wasn't installed and
  launched first: the first Chromium 158 Dev build aborted at every start on Android, while
  every gate had run a build that said 0.3.10 (2026-11-26).

## How much to test

Sudipta, 2026-12-25: "we can move fast and break things more". This replaces the rules of
2026-12-07.

- **Only these hold a release:** the app doesn't start or crashes in ordinary use; a person's
  data can be lost; the update to the next version could break; a safety hole that is new.
  Something that used to work and now doesn't goes in the notes and is fixed next, unless he
  would meet it every day.
- **A Dev goes out** as soon as the feature's own tests, one start and one update pass. No full
  mock or phone run before it. When the engine or Chromium changed: one Mac run and one phone.
- **One feature per Dev,** out when it's ready. No batches to wait for.
- **A Stable is a published Dev's app code, whatever its age,** with nothing from the first rule
  known about it: no gate of its own, only the update and launch checks on its own files.
- **The full runs are Sunday's,** on main as it is, and the tester's. They hold no release.
- **Fix forward or revert.** A one-off failure isn't repeated to explain it; it goes on the
  tester's list of small flaws.
- **Neither channel waits for a go.** Publish when the above is met, then send the orchestrator
  the links.
- **After each Stable,** the "Now" part of memd's Project B task page and its line in the index
  say the version, the date and what's in it.
- A run on the Mac uses the official build, the one published: `RELEASE=1 OUT=out/rel
  tools/build.sh` and `OUT=out/rel tools/package.sh`, run as one under `out/.pb-build.lock`.
- These stay whatever the change: Go's tests, the panic and FATAL checks, the symbols kept for
  each release, and the install-and-launch check and download check of the published files.
- A phone run on the version just published can update itself in the middle, as 0.3.19's did:
  stop phone runs before a publish.

## Learned

- The APK step waits for the candidate build: both write `shell/dist`.
- A session's "all passed" may come from one layout's log. Trust the candidate's mock run.
- A new worktree needs `.tools` (chromedriver, the mock extension store) before its mock
  run, or the run stops at the extensions group.
- A slot once given back is the tester's again: ask before even a minute's rerun on it.
- Before landing a handed-over commit a person would notice, check it has a `Notes:` line, and
  add one if not: a Dev build's notes are those lines alone, and the importer's went out unnamed.
- A `Notes:` line that names a platform comes from a run on that platform: ask for the run, or
  take the platform out. Three lines said extensions were on by default on Linux, whose builds
  leave them out, and were published (2026-12-24).
- Push nothing to main while a `pb-release` job runs: release.sh dev checks main after its mock. Nor
  between a Dev build's two halves: the second goes out only while main is still the commit the
  first was published from, so tell the sessions main opens after the second (2026-12-25).
- Push the commit you checked, by its id (`git push origin <sha>:main`), never a branch's name: a
  branch can gain a commit between your check and the push, and d993d88f went to main unread.
- A Stable release moves Dev to it as well (Sudipta, 2026-11-22: "the dev channel should also get
  stable releases when we release one... that includes all the dev before it"). release.sh does
  it and stops unless the manifest then names the version on both; 0.3.9 left Dev behind.
- Each Stable ships the Linux beta too, unless he says otherwise (the orchestrator, 2026-11-26,
  after 0.3.12's Google fix nearly skipped Linux): the Linux build, flatpak-release.sh with its
  restart check, its files on the release's tag, then Pages again until linux.json names it.
- Read every hand-over's file list as well as its names (`git diff --stat`): a vitest cache in
  `shell/src/apps/node_modules` passed a names grep and broke a gate's shell build (2026-11-26).
- A branch goes off GitHub once its work is on main: `git push origin --delete <branch>`, after
  `git merge-base --is-ancestor origin/<branch> origin/main`. GitHub only: the local branch and its
  worktree stay with their session. `web-features-research` stays, as docs/web-features.md links
  to it. 851 had piled up by 2026-12-28.
