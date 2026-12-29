#!/bin/bash
# Publishes the version in VERSION as a GitHub release: the release build, the signed app,
# the DMG people install from, the zip the updater downloads, the signed Android APK, and the
# manifest every installed copy checks. Runs on the build Mac only, where Chromium, the
# Android build's VM and the signing keys are. Flat on purpose.
#
#   tools/release.sh       # Stable: VERSION, after the full run (docs/releasing.md)
#   tools/release.sh dev   # Dev: main as it is, after Go's tests
#   tools/release.sh version dev   # prints the next Dev version, for a gate to build and run
#
# A Dev build publishes the version and commit its gate ran: PB_APP_VERSION, from
# `tools/release.sh version dev` at the gate's start and written into VERSION before its builds,
# and PB_GATED_COMMIT, the tip the gate tested, which must be main. On 2026-11-26 the gates ran
# APKs built with VERSION 0.3.10 while the published one said 0.3.11-dev.<time>, and that one
# aborted at every start on Android (docs/releasing.md, "Dev builds").
#
# Both channels' manifest lives on the pre-release tagged channels, which every copy reads
# (docs/release-channels.md). A Dev build is the next patch with the time, 0.3.9-dev.<UTC
# minute> while VERSION is 0.3.8; its assets go on that pre-release, and the Dev build two back
# goes: the one before stays, so a rollback is one manifest edit (tools/dev-rollback.sh).
#
# A Dev build may go out one platform at a time, each as soon as its own checks pass:
# PB_PLATFORMS=mac or PB_PLATFORMS=android builds, launch-checks and publishes that one alone,
# and the other follows under the same version while main is still the gated commit
# (docs/releasing.md, "One platform at a time"). Unset, it is both, and Stable is always both.
# The first half needs PB_LEAVES_OUT=<the other>, as copies on that one are offered nothing till then.
#
# Needs gh (logged in) and amarit v0.8.0 or later, v0.14.0 for PB_PLATFORMS (go install github.com/debkosh/amarit/cmd/amarit@latest).
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
if [ "${1:-}" = version ]; then
  [ "${2:-}" = dev ] || { echo "usage: tools/release.sh version dev"; exit 2; }
  PATH=$PATH:$HOME/go/bin amarit next-version -pre dev "$(tr -d '[:space:]' < "$ROOT/VERSION")"
  exit 0
fi
CHANNEL=${1:-stable}
case $CHANNEL in stable | dev) ;; *) echo "usage: tools/release.sh [dev]"; exit 2 ;; esac
PLATFORMS=${PB_PLATFORMS:-mac android}
case $PLATFORMS in "mac android" | mac | android) ;; *) echo "PB_PLATFORMS is mac, android or unset for both"; exit 2 ;; esac
[ "$CHANNEL" = dev ] || [ "$PLATFORMS" = "mac android" ] || { echo "a Stable release is both platforms: unset PB_PLATFORMS"; exit 2; }
on() { case " $PLATFORMS " in *" $1 "*) return 0 ;; esac; return 1; }
cd "$ROOT"
[ -z "$(git status --porcelain)" ] || { echo "uncommitted changes; a release is what is committed"; exit 1; }
# A fix of the Stable alone, PB_HOTFIX=1 tools/release.sh: branch stable-<VERSION>, cut from the
# Stable's tag with the fix on it, as main holds more by then. Only stable is pointed at it: the
# Dev builds hold the fix and more, so a copy on Dev is offered nothing (docs/releasing.md).
FROM=main
if [ "${PB_HOTFIX:-}" = 1 ]; then
  [ "$CHANNEL" = stable ] || { echo "PB_HOTFIX is a Stable release's"; exit 2; }
  FROM=stable-$(tr -d '[:space:]' < VERSION)
fi
# A release is main as pushed: other sessions' checkouts or resets here would publish whatever
# they left, so refuse anything else.
[ "$(git branch --show-current)" = "$FROM" ] || { echo "the checkout is not on $FROM ($(git rev-parse --short HEAD)); a release is $FROM"; exit 1; }
git fetch -q origin "$FROM"
[ "$(git rev-parse HEAD)" = "$(git rev-parse "origin/$FROM")" ] || { echo "$FROM is not origin/$FROM; push the bump first, or fast-forward to origin/$FROM"; exit 1; }
# Before the tests: a Dev build is the version and commit its gate ran.
if [ "$CHANNEL" = dev ] && { [ -z "${PB_APP_VERSION:-}" ] || [ "${PB_GATED_COMMIT:-}" != "$(git rev-parse HEAD)" ]; }; then
  echo "a Dev build needs PB_APP_VERSION and PB_GATED_COMMIT (main, $(git rev-parse --short HEAD)) from the gate that ran it: see the top of this file"; exit 1
fi
# The channel holds one version for every platform, so a version published for one leaves copies on
# the other with nothing to update to until its half follows. 0.3.18-dev.202612240718 went out as
# the Mac's alone, with no Android half planned, and phones a version behind were offered nothing.
# So a first half names who waits, PB_LEAVES_OUT=android, and its releaser publishes that next.
if [ "$CHANNEL" = dev ] && [ "$PLATFORMS" != "mac android" ]; then
  now=$(gh release download channels --repo debkosh/project-b --pattern releases.json -O -) ||
    { echo "RESULT=failed can't read the manifest on channels"; exit 1; }
  left=$(python3 tools/release_versions.py left-out /dev/stdin "$PB_APP_VERSION" $PLATFORMS <<<"$now")
  if [ "$left" != "${PB_LEAVES_OUT:-}" ]; then
    echo "$PB_APP_VERSION for $PLATFORMS alone leaves these with no update until their own half is out: ${left:-none}."
    echo "RESULT=failed to go on, set PB_LEAVES_OUT='$left', and publish that half next (docs/releasing.md, One platform at a time)"; exit 1
  fi
fi
# The shell's packages, which the shell build and the mock suite need: on 2026-11-26 they were
# gone from this checkout (an npm ci in a worktree whose shell/node_modules linked here), and the
# Dev build's mock failed 40 suites over it instead of saying so.
for pkg in vite playwright; do
  [ -d "shell/node_modules/$pkg" ] || { echo "RESULT=failed shell/node_modules has no $pkg: run npm install in this checkout's shell/ (docs/releasing.md, Traps)"; exit 1; }
done
# A Dev build's tests, before the build lock: Go's, which build nothing in out/. The mock suite is
# the feature's own, for what it touched, and Sunday's in full (roles/release.md).
# The second platform of the Dev build out now skips them when that build's notes name this very
# commit: its first platform's publish ran them on it (docs/releasing.md, "One platform at a time").
if [ "$CHANNEL" = dev ] && [ "${PB_BUILD_LOCKED:-}" != 1 ]; then
  published=""
  if [ "$PLATFORMS" != "mac android" ]; then
    published=$(gh release download channels --repo debkosh/project-b --pattern "notes-$PB_APP_VERSION.md" -O - 2>/dev/null |
      sed -n 's/^<!-- commit: \([0-9a-f]*\) -->$/\1/p') || published=""
  fi
  if [ -n "$published" ] && [ "$published" = "$(git rev-parse HEAD)" ]; then
    echo "=== $(date '+%F %T') Go's tests skipped: $PB_APP_VERSION's first platform was published from this commit, $published, after they passed on it"
  else
    echo "=== $(date '+%F %T') Go's tests"
    mkdir -p build
    { go -C core vet -tags sqlite_fts5 ./... && go -C core test -tags sqlite_fts5 ./...; } > build/dev-tests.log 2>&1 || { tail -40 build/dev-tests.log; echo "RESULT=failed tests; build/dev-tests.log"; exit 1; }
  fi
fi
# The release builds into the shared out/, so it holds out/.pb-build.lock from here until its files
# are built, as tools/build.sh does for one build, and its builds see PB_BUILD_LOCKED=1 and don't wait.
if [ "${PB_BUILD_LOCKED:-}" != 1 ]; then
  mkdir -p "$ROOT/chromium/src/out"
  exec python3 -I -c 'import fcntl, os, sys
f = open(sys.argv[1], "a")
fcntl.flock(f, fcntl.LOCK_EX)
os.set_inheritable(f.fileno(), True)
os.environ["PB_BUILD_LOCKED"] = "1"
os.environ["PB_BUILD_LOCK_FD"] = str(f.fileno())
os.execv("/bin/bash", ["/bin/bash"] + sys.argv[2:])' "$ROOT/chromium/src/out/.pb-build.lock" "$0" "$@"
fi
REPO=debkosh/project-b
VERSION=$(tr -d '[:space:]' < "$ROOT/VERSION")
CHANNELS=channels
DIST=$ROOT/build/dist
PATH=$PATH:$HOME/go/bin
NOTES=shell/src/apps/settings/release-notes.md

if [ "$CHANNEL" = stable ]; then
  TAG=v$VERSION
  if gh release view "$TAG" --repo "$REPO" >/dev/null 2>&1; then echo "$TAG is already released; bump VERSION"; exit 1; fi
  # This release's notes, which the app shows in Settings' About and the release carries beside
  # its manifest: they must be this version's (docs/releasing.md).
  [ "$(sed -n 's/^# //p' "$NOTES" | head -1)" = "$VERSION" ] || { echo "$NOTES is for $(sed -n 's/^# //p' "$NOTES" | head -1), not $VERSION; write this release's notes first"; exit 1; }
else
  STABLE=$VERSION
  VERSION=${PB_APP_VERSION:?PB_APP_VERSION: the Dev version the gate built and ran, from tools/release.sh version dev}
  [ "${PB_GATED_COMMIT:?PB_GATED_COMMIT: the commit the gate tested}" = "$(git rev-parse HEAD)" ] ||
    { echo "main is $(git rev-parse --short HEAD), not the gated $PB_GATED_COMMIT: run the gate on main as it is"; exit 1; }
  # The next patch's Dev build: what tools/release.sh version dev made, newer than this Stable.
  [ "${VERSION%-dev.*}" = "$(amarit next-version -pre dev "$STABLE" | sed 's/-dev\..*//')" ] &&
    python3 tools/release_versions.py newer "$VERSION" "$STABLE" ||
    { echo "$VERSION isn't a Dev build of the patch after $STABLE"; exit 1; }
  # Every build reads VERSION: the app's bundle, the Go library and the APK; and its notes are
  # the page's own. Both go back to main's when the script ends, however it ends.
  trap 'git checkout -q -- VERSION "$NOTES"' EXIT
  printf '%s\n' "$VERSION" > VERSION
  # The notes: the changes since the Dev build before this one, from the commit its notes
  # name, or since the Stable release when there is none (tools/dev_notes.py).
  prev=$(mktemp -d)
  since=""
  if gh release download "$CHANNELS" --repo "$REPO" --pattern releases.json -D "$prev" 2>/dev/null; then
    last=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("channels", {}).get("dev", ""))' "$prev/releases.json")
    # The second platform of the Dev build out now goes under its version and with its notes:
    # only a platform the manifest has no file for yet.
    same=""
    if [ "$VERSION" = "$last" ] && [ "$PLATFORMS" != "mac android" ]; then
      target=darwin/arm64; [ "$PLATFORMS" = android ] && target=android/arm64 || true
      python3 -c 'import json,sys; sys.exit(sys.argv[2] in json.load(open(sys.argv[1]))["releases"][sys.argv[3]]["assets"])' \
        "$prev/releases.json" "$target" "$VERSION" ||
        { echo "$VERSION is out on Dev with $target already"; exit 1; }
      gh release download "$CHANNELS" --repo "$REPO" --pattern "notes-$VERSION.md" -O "$NOTES" --clobber
      same=1
    elif [ -n "$last" ] && ! python3 tools/release_versions.py newer "$VERSION" "$last"; then
      echo "$VERSION isn't newer than the Dev build published now, $last: run the gate again for a new version"; exit 1
    fi
    if [ -z "$same" ] && [ -n "$last" ] && gh release download "$CHANNELS" --repo "$REPO" --pattern "notes-$last.md" -D "$prev" 2>/dev/null; then
      since=$(sed -n 's/^<!-- commit: \([0-9a-f]*\) -->$/\1/p' "$prev/notes-$last.md")
    fi
  fi
  rm -rf -- "${prev:?}"
  if [ -z "${same:-}" ]; then
    git cat-file -e "${since:-none}^{commit}" 2>/dev/null || since="v$STABLE"
    python3 tools/dev_notes.py "$VERSION" "$since" > "$NOTES"
  fi
fi

# The channels release keeps the newest Dev build's files besides the one just published, and
# drops older ones (tools/release_versions.py prune-dev). amarit's -prune dropped the Dev build
# Dev pointed at until now, so on 2026-11-26 a Dev build that crashed at start couldn't be rolled
# back to the one before it: its files were gone.
prune_dev_files() {
  local names gone n
  names=$(gh release view "$CHANNELS" --repo "$REPO" --json assets --jq '.assets[].name')
  # shellcheck disable=SC2086
  gone=$(python3 tools/release_versions.py prune-dev "$VERSION" $names)
  for n in $gone; do
    gh release delete-asset "$CHANNELS" "$n" --repo "$REPO" -y
  done
}

# The blocking catalogue against Brave's, for the releaser to read; it never stops a release.
python3 -I tools/lists-vs-brave.py || true
rm -rf "$DIST" && mkdir -p "$DIST"
# The notes beside the manifest, by version, which a copy shows as "Coming in" while it
# downloads the release (docs/updates.md).
cp "$NOTES" "$DIST/notes-$VERSION.md"
if on mac; then
echo "=== $(date '+%F %T') release build"
RELEASE=1 OUT=out/rel tools/build.sh | tail -3
echo "=== $(date '+%F %T') package"
OUT=out/rel tools/package.sh
cp build/project-b.dmg "$DIST/Project-B-$VERSION.dmg"
ditto -c -k --keepParent "build/package/Project B.app" "$DIST/Project-B-$VERSION-darwin-arm64.zip"
# The symbols for this build's crash reports, kept by version under the names it ships
# (tools/symbolize.py): an official Mac build ships stripped, and Chromium keeps each binary's
# unstripped copy beside it in out/rel, which the next release build replaces. About 320 MB;
# every Stable's are kept, and the newest five Devs'.
MAC_SYMBOLS=${PB_SYMBOLS_DIR:-$HOME/PW_TOOLS/project-b-release/$VERSION/symbols}/mac-arm64
mkdir -p "$MAC_SYMBOLS" || { echo "RESULT=failed no $MAC_SYMBOLS; nothing was published"; exit 1; }
for f in libproject_b_content.dylib project_b project_b_helper chrome_crashpad_handler libvk_swiftshader.dylib libvulkan.dylib; do
  cp "$ROOT/chromium/src/out/rel/$f.unstripped" "$MAC_SYMBOLS/$f" ||
    { echo "RESULT=failed $f's unstripped copy didn't go to $MAC_SYMBOLS; nothing was published"; exit 1; }
  # A copy left from an older build, of a target that didn't link again, would be kept under
  # this version: each must be the shipped binary's own build.
  shipped=$(find "build/package/Project B.app" -type f -name "$f" | head -1)
  [ -n "$shipped" ] && [ "$(dwarfdump --uuid "$MAC_SYMBOLS/$f" | awk '{print $2}')" = "$(dwarfdump --uuid "$shipped" | awk '{print $2}')" ] ||
    { echo "RESULT=failed $f's symbols don't match the app; nothing was published"; exit 1; }
done
ls -dt "$HOME"/PW_TOOLS/project-b-release/*-dev.*/symbols/mac-arm64 2>/dev/null | tail -n +6 |
  while read -r old; do rm -rf "${old:?}"; done
fi

if on android; then
echo "=== $(date '+%F %T') Android"
tools/build.sh android arm64
tools/package.sh android
# The APK people install from, and the same file under the name amarit.json's one asset
# pattern gives every target, for the updater. An APK is a zip.
cp build/android/project-b-content.apk "$DIST/Project-B-$VERSION.apk"
cp build/android/project-b-content.apk "$DIST/Project-B-$VERSION-android-arm64.zip"
# The symbols for this APK's crash reports, kept by version (tools/symbolize.py): build.sh took
# them out of the container with the APK, before anything else could build there.
SYMBOLS=${PB_SYMBOLS_DIR:-$HOME/PW_TOOLS/project-b-release/$VERSION/symbols}/android-arm64
mkdir -p "$SYMBOLS" && cp build/android/lib.unstripped/*.so "$SYMBOLS/" ||
  { echo "RESULT=failed the APK's unstripped libraries didn't go to $SYMBOLS; nothing was published"; exit 1; }
fi
# Each update file's size beside the one its channel points at now. 0.3.20-dev.202612260655's APK
# went out 32 MB bigger than the Dev before it, all of Chrome's texts in every language, brought
# in by one dependency, and every test passed. A jump that is meant goes on with PB_BIGGER=1.
files=()
if on mac; then files+=("mac=$DIST/Project-B-$VERSION-darwin-arm64.zip"); fi
if on android; then files+=("android=$DIST/Project-B-$VERSION-android-arm64.zip"); fi
now=$(gh release download "$CHANNELS" --repo "$REPO" --pattern releases.json -O -) ||
  { echo "RESULT=failed can't read the manifest on channels; nothing was published"; exit 1; }
echo "=== $(date '+%F %T') sizes"
python3 tools/release_versions.py sizes /dev/stdin "$CHANNEL" "${files[@]}" <<<"$now" || [ "${PB_BIGGER:-}" = 1 ] ||
  { echo "RESULT=failed a file grew by 5 MB or more: find out why, or set PB_BIGGER=1; nothing was published"; exit 1; }
# What is left needs only build/dist, so the build lock goes back: held through the tester's checks,
# it kept three other sessions' Mac builds waiting on 2026-12-29.
if [ -n "${PB_BUILD_LOCK_FD:-}" ]; then
  python3 -I -c 'import fcntl, sys; fcntl.flock(int(sys.argv[1]), fcntl.LOCK_UN)' "$PB_BUILD_LOCK_FD"
  echo "=== $(date '+%F %T') the build lock is free"
fi
# Nothing goes up that wasn't installed and started first: the exact signed APK, fresh, on each
# emulator in PB_LAUNCH_EMULATORS (emu-16k and emu-29 by default), up 30 s after its start, and
# the exact DMG installed in the VM and its window checks run. On 2026-11-26 a Dev APK that
# aborted at every start was published, since every gate had run another build of it. The
# emulators and the VM are the tester's: this waits for the go-launch file the tester touches,
# with no way round it. The Linux Flatpak gets the same from flatpak-release.sh's restart check.
LAUNCH=${PB_LAUNCH_DIR:-$HOME/PW_TOOLS/project-b-release/launch-$VERSION}
mkdir -p "$LAUNCH"
# A go-launch left from an earlier run of this version, its other platform's or a stopped one,
# is not the tester's word for this one: on 2026-12-07 the Android half of a version went straight
# into its launch check on the Mac half's file, with no emulator restart and before its drives.
rm -f "${LAUNCH:?}/go-launch"
echo "=== $(date '+%F %T') launch check: waiting for $LAUNCH/go-launch from the tester"
until [ -f "$LAUNCH/go-launch" ]; do sleep 30; done
if on android; then
for serial in ${PB_LAUNCH_EMULATORS:-emulator-5602 emulator-5604}; do
  python3 tools/launch_check_android.py "$serial" "$DIST/Project-B-$VERSION.apk" ||
    { echo "RESULT=failed the APK doesn't stay up on $serial; nothing was published"; exit 1; }
done
fi
if on mac; then
# The VM runs in a window on this Mac's desktop, which a locked screen doesn't draw: the check
# would fail with "the VM didn't start", as the Mac half of 0.3.15-dev.202612080702 did on
# 2026-12-08. A locked screen waits instead, with one line the releaser passes on at once.
# deskrig's answer is read whole before grep: piped, grep -q's early exit gave deskrig a SIGPIPE
# under pipefail, so a locked screen read as unlocked.
locked() { local s; s=$(deskrig --target local status 2>/dev/null) || true; grep -q '^screen locked: true' <<<"$s"; }
if locked; then
  echo "=== $(date '+%F %T') the Mac's screen is locked; waiting for an unlock"
  while locked; do sleep 30; done
  echo "=== $(date '+%F %T') the screen is unlocked; the launch check goes on"
fi
tools/vm/run.sh "$DIST/Project-B-$VERSION.dmg" windows > "$LAUNCH/vm.txt" 2>&1 ||
  { tail -20 "$LAUNCH/vm.txt"; echo "RESULT=failed the DMG in the VM ($LAUNCH/vm.txt); nothing was published"; exit 1; }
fi
echo "=== $(date '+%F %T') launch check passed; the emulators and the VM are the tester's again"
# amarit publish keeps both channels' manifest on the channels pre-release, making it the first
# time from the Stable release published last, which is where copies from before channels read.
CODE=$(amarit version-code "$VERSION")
if [ "$CHANNEL" = dev ]; then
  # A Dev build's assets are on the channels pre-release, beside the manifest. The Dev build it
  # replaces keeps its files, so pointing Dev back at it is one manifest edit; the one before
  # that goes (prune_dev_files).
  # One platform names its target, and the manifest keeps the other's file for this version.
  targets=() files=() links=""
  case $PLATFORMS in mac) targets=(-target darwin/arm64) ;; android) targets=(-target android/arm64) ;; esac
  for f in dmg apk; do
    [ -f "$DIST/Project-B-$VERSION.$f" ] || continue
    files+=("$DIST/Project-B-$VERSION.$f"); links+=" https://github.com/$REPO/releases/download/$CHANNELS/Project-B-$VERSION.$f"
  done
  echo "=== $(date '+%F %T') publish $VERSION ($PLATFORMS) on $CHANNELS"
  amarit publish -github "$REPO" -tag "$CHANNELS" -version "$VERSION" -version-code "$CODE" -channel dev \
    -url '{asset}' -dist "$DIST" -out "$DIST/releases.json" ${targets[@]+"${targets[@]}"} "${files[@]}" "$DIST/notes-$VERSION.md"
  prune_dev_files
  echo "RESULT=ok $VERSION$links"
  exit 0
fi
cp "$NOTES" "$DIST/release-notes.md"
# The same DMG and APK under names that don't change, which the homepage links to as
# releases/latest/download/Project-B.dmg and .apk: always the newest Stable.
cp "$DIST/Project-B-$VERSION.dmg" "$DIST/Project-B.dmg"
cp "$DIST/Project-B-$VERSION.apk" "$DIST/Project-B.apk"

# Where Dev points now, which a fix of the Stable leaves alone: read before anything goes out.
DEV_NOW=$(gh release download "$CHANNELS" --repo "$REPO" --pattern releases.json -O - | python3 -c 'import json,sys; print(json.load(sys.stdin)["channels"].get("dev", ""))')
[ "$FROM" = main ] || [ -n "$DEV_NOW" ] || { echo "RESULT=failed the manifest names no Dev build; nothing was published"; exit 1; }
echo "=== $(date '+%F %T') publish $TAG"
git tag -a "$TAG" -m "Project B $VERSION"
git push origin "$TAG"
# The numbered release first, so the manifest never names a file not there yet; then the
# manifest on channels, and the same manifest on the release, where copies from before
# channels read it.
gh release create "$TAG" "$DIST"/* --repo "$REPO" --title "Project B $VERSION" \
    --notes "Project B $VERSION for Apple silicon Macs and arm64 Android phones. Install once from the DMG or the APK; an installed copy updates itself from here.

$(grep '^- ' "$NOTES")$(
        [ -f "docs/test-reports/$VERSION.md" ] && printf '\n\nTests: https://github.com/%s/blob/%s/docs/test-reports/%s.md' "$REPO" "$TAG" "$VERSION")"
amarit publish -github "$REPO" -tag "$CHANNELS" -version "$VERSION" -version-code "$CODE" -dist "$DIST" -out "$DIST/releases.json"
# Dev takes the Stable release too: a Stable release holds every Dev build before it, and a Dev
# build sorts below its Stable (0.3.9-dev.* < 0.3.9), so a copy on Dev was never offered 0.3.9.
# The last Dev build keeps its files, as after a Dev build's own publish; the next Dev build is
# 0.3.10-dev.*, its notes since this tag.
if [ "$FROM" = main ]; then
  amarit publish -github "$REPO" -tag "$CHANNELS" -version "$VERSION" -version-code "$CODE" -channel dev \
    -dist "$DIST" -out "$DIST/releases.json"
  dev=$VERSION
else
  dev=$DEV_NOW
fi
channels=$(python3 -c 'import json,sys; c=json.load(open(sys.argv[1]))["channels"]; print(c.get("stable", ""), c.get("dev", ""))' "$DIST/releases.json")
[ "$channels" = "$VERSION $dev" ] || { echo "RESULT=failed the manifest's channels are $channels, not stable at $VERSION and dev at $dev"; exit 1; }
gh release upload "$TAG" "$DIST/releases.json" --repo "$REPO" --clobber
gh release upload "$CHANNELS" "$DIST/notes-$VERSION.md" --repo "$REPO" --clobber
# No new Dev build came, so none goes.
[ "$FROM" != main ] || prune_dev_files
echo "RESULT=ok $TAG"
