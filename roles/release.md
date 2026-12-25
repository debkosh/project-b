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
  lands on main as it comes, once Go's tests and the mock suite pass on it, and goes out at
  once with `tools/release.sh dev`; send the orchestrator its DMG and APK links. Stable is cut
  from main with the full run, as above.

- Read each release's `lists-vs-brave:` lines and send any catalogue change they call for as its
  own commit ([docs/releasing.md](../docs/releasing.md), [docs/blocking.md](../docs/blocking.md#the-catalogue)).
  When they say the lists were last published a day or more ago, tell the orchestrator within
  the hour: the Lists workflow is failing, and no failed scheduled run tells anyone (it failed
  from 2026-12-07 to 12-09 unseen).
- A hotfix runs Go's tests and the mock suite alone, not the desk and Android groups, so
  several can go out in one release and work stays quick: Sudipta, 2026-11-20, "yes hotfixes
  skip tests so that we can merge multiple in one release... and keep our development speedy".
- Every Android gate also launches its APK on emu-16k (Android 16, 16 KB pages), and a Stable
  runs all of drive_android there. A gate builds with the version it will publish
  (docs/releasing.md, "Dev builds"), and nothing is published that wasn't installed and
  launched first: the first Chromium 158 Dev build aborted at every start on Android, while
  every gate had run a build that said 0.3.10 (2026-11-26).

## How much to test

Sudipta, 2026-12-07, "we over-test". The gate is release's; a hand-over brings only the
feature's own tests and one platform's app run, and no full run of its own.

- A full gate (desk, VM, Linux, drive_android on emu-37, emu-29 and emu-16k) only for engine
  or native changes. A Go-only or shell-only change gets Go, the mock, and the part it touches
  on one platform.
- A test-only fix rides in the next batch, with no gate of its own.
- A one-off failure gets one rerun. If that passes, note it in the publish log and go on; dig in
  only if it fails twice, or if a person would see the problem.
- Dev publishes each platform as it passes.
- A gate's desk part runs on the official Mac build, the one published: its app comes from
  `RELEASE=1 OUT=out/rel tools/build.sh` and `OUT=out/rel tools/package.sh`, run as one under
  `out/.pb-build.lock`, so a publish can't build or pack in out/rel between them. Every gate had
  run a plain build, and a published Mac copy's crash reports lacked the CHECK message they all
  had (the orchestrator, 2026-12-08). Android and Linux have no official build: the gate's is
  the one published.
- A check that prints SKIP, a public test host's load failing before any certificate came (a
  reset, a timeout, a name that won't resolve), doesn't fail a gate. A batch that touches
  certificates, the error page or the verifier must see those checks run, not skip, once
  before it publishes: rerun the part until they do. badssl.com reset its connections in
  gate-om's phone drives (the orchestrator, 2026-12-08).
- These stay whatever the change: the Go step's race guard, the panic and FATAL checks, the
  symbols kept for each release, and the install-and-launch check and download check of the
  published files.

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
