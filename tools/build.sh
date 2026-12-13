#!/bin/bash
# Builds the app for a platform and cpu. Flat on purpose; safe to re-run.
#
#   tools/build.sh                   # the Mac, arm64: build/pb/project_b
#   tools/build.sh android arm64     # the APK, in container pb: build/android/content-unsigned.apk
#
# tools/package.sh <platform> then packs and signs what it built.
#
# The Mac build makes the library and two binaries.
# RELEASE=1 OUT=out/rel tools/build.sh makes an official-style build: no DCHECKs, link-time
# optimisation, no symbols. It takes hours and can't be rebuilt quickly.
# Every build flag (core/flags/registry.json) is built in unless WITHOUT names it:
# WITHOUT=extensions tools/build.sh. GN, Go's build tags and the shell all read it from
# there (docs/flags.md). Keep such a build in a folder of its own (OUT=out/noext), so
# switching doesn't rebuild either.
# Ninja builds the shell's pages into $OUT/shell (engine/build_shell.py) before Go, which
# holds them (core/shellfiles), so any build of project_b has a current shell.
# Compiles go to a remote build server when one answers at PB_REMOTE (default
# localhost:8980), and the build is local otherwise; PB_REMOTE=off keeps it local. The
# commands are the same either way. Setting a server up: docs/remote-build.md.
set -uo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
SRC=$ROOT/chromium/src
PLATFORM=${1:-mac}
CPU=${2:-arm64}
case "$PLATFORM $CPU" in
  "mac arm64" | "android arm64" | "linux arm64") ;;
  *) echo "RESULT=failed there is no $PLATFORM $CPU build yet: tools/build.sh [mac|android|linux] [arm64]"; exit 1 ;;
esac

if [ "$PLATFORM" = linux ]; then
  # The Linux app of this checkout, built in container pb like the APK
  # (tools/linux/engine-build.sh), into its out/linux-<cpu>, which the headless run uses where
  # it is (tools/linux/headless.sh). It takes the container's build lock, so it and an APK
  # build take turns; it takes no lock of the Mac's APK build, whose wait gives up after two
  # hours. Run it as an amarit job, in a slot from the tester (docs/research/linux.md).
  set -e
  if [ -z "${PB_LINUX_LOCKED:-}" ]; then
    mkdir -p "$HOME/.cache"
    exec env PB_LINUX_LOCKED=1 /usr/bin/lockf "$HOME/.cache/project-b-linux-build.lock" "$0" "$@"
  fi
  export PATH=$HOME/.local/bin:/opt/homebrew/bin:$PATH
  export DOCKER_HOST=unix://$HOME/.colima/pb-android/docker.sock
  cd "$ROOT"
  # Linux carries every desktop shell, built here: the container has no Node.
  echo "=== $(date '+%F %T') build the shell"
  (cd shell && npm run build --silent)

  echo "=== $(date '+%F %T') start the VM and hold it up"
  # Held up from starting the container to this build's end, /work/.vm-in-use.lock shared, as
  # the APK build does (its note below): another build ending meanwhile leaves the VM up.
  # tools/colima-vm.sh starts and stops it one caller at a time.
  hold=vm-hold-$$
  trap '"$ROOT/tools/colima-vm.sh" down "$hold"' EXIT
  "$ROOT/tools/colima-vm.sh" up "$hold" || { echo "RESULT=failed the VM didn't start"; exit 1; }

  echo "=== $(date '+%F %T') copy the tree in"
  docker exec pb sh -c 'rm -rf /work/linux-release && mkdir /work/linux-release'
  { git ls-files -z core browserdata oskit engine tools/linux/engine-build.sh VERSION CHROMIUM_VERSION; find shell/dist -type f -print0; } |
    COPYFILE_DISABLE=1 tar -c --no-xattrs --no-mac-metadata --null -T - |
    docker exec -i pb tar -x -C /work/linux-release

  echo "=== $(date '+%F %T') build"
  docker exec -e REPO=/work/linux-release -e CPU="$CPU" -e WITHOUT="${WITHOUT:-extensions}" pb \
    bash /work/linux-release/tools/linux/engine-build.sh
  git -C "$ROOT" rev-parse HEAD | docker exec -i pb sh -c "cat > /work/chromium/src/out/linux-$CPU/project_b.commit"
  # The app's files, staged for the Flatpak (tools/linux/flatpak-release.sh), while the VM is
  # still held up, with the commit they were built from.
  mkdir -p "$ROOT/build/linux"
  tools/linux/stage.sh "$CPU" "$ROOT/build/linux/stage-$CPU.tar.gz" project_b
  git -C "$ROOT" rev-parse HEAD > "$ROOT/build/linux/commit"
  echo "RESULT=ok $(date '+%F %T')"
  exit 0
fi

if [ "$PLATFORM" = android ]; then
  # The APK of this checkout: the files git tracks in the trees the APK takes, and the built
  # shell, copied into the Linux VM's container and built there incrementally
  # (tools/android-content-build.sh), whichever worktree the container mounts. Starts the VM,
  # and stops it after.
  set -e
  # One run at a time on this Mac, from any checkout, waiting its turn: every run empties the
  # container's /work/release and stops the VM at its end, so a second run beside a first wiped
  # its tree or stopped the VM under it (0.2.101's APK, 2026-11-19). The lock is the Mac's, held
  # for the whole run, as the build's own lock inside the container is taken too late for that.
  # Its name is the one tools/android-release.sh took, which older checkouts still run.
  if [ -z "${PB_APK_LOCKED:-}" ]; then
    mkdir -p "$HOME/.cache"
    echo "=== $(date '+%F %T') waiting for any other APK build on this Mac to end"
    exec env PB_APK_LOCKED=1 /usr/bin/lockf -t 7200 "$HOME/.cache/project-b-android-release.lock" "$0" "$@"
  fi
  export PATH=$HOME/.local/bin:/opt/homebrew/bin:$PATH
  export DOCKER_HOST=unix://$HOME/.colima/pb-android/docker.sock
  cd "$ROOT"
  # The APK carries the shell built from this checkout, not whatever shell/dist last held.
  echo "=== $(date '+%F %T') build the shell"
  (cd shell && npm run build --silent)

  echo "=== $(date '+%F %T') start the VM and hold it up (waits while a job holds /work/.vm-in-use.lock alone)"
  # Stopped after, unless another session's build holds the VM (tools/android-content-build.sh's
  # lock), which stopping would kill. Another long job in the container that needs the VM up,
  # such as a Linux build, holds /work/.vm-in-use.lock for as long as it runs (docs/android.md),
  # and the VM stays up for it too.
  # This build holds /work/.vm-in-use.lock, shared, from the moment it starts the container until
  # its own end, so another build ending meanwhile leaves the VM up. The container's build lock
  # alone came too late: it is taken only once the build starts, and a build ending while this
  # one copied its tree in stopped the VM under it, twice on 2026-11-20. The hold goes first
  # in the exit, so this build's own check doesn't see it.
  # tools/colima-vm.sh starts and stops it one caller at a time.
  hold=vm-hold-$$
  trap '"$ROOT/tools/colima-vm.sh" down "$hold"' EXIT
  "$ROOT/tools/colima-vm.sh" up "$hold" || { echo "RESULT=failed the VM didn't start"; exit 1; }

  echo "=== $(date '+%F %T') copy the tree in"
  docker exec pb sh -c 'rm -rf /work/release && mkdir /work/release'
  { git ls-files -z core browserdata oskit engine tools/android-content-build.sh VERSION CHROMIUM_VERSION; find shell/dist -type f -print0; } |
    COPYFILE_DISABLE=1 tar -c --no-xattrs --no-mac-metadata --null -T - |
    docker exec -i pb tar -x -C /work/release

  echo "=== $(date '+%F %T') build"
  if ! docker exec -e REPO=/work/release pb nice -n 10 bash /work/release/tools/android-content-build.sh | tail -5; then
    # Why it failed is in the container, which the exit stops: its end goes in this log.
    echo "=== the build failed; the end of siso's output:"
    docker exec pb sh -c 'tail -c 6000 "${WORK:-/work}/chromium/src/out/android/siso_output" 2>/dev/null || echo "(no siso_output)"'
    echo "RESULT=failed build"
    exit 1
  fi

  # The container's out dir is the next build's, from any checkout, so the APK comes out now,
  # still under the lock, with the commit it was built from, which tools/package.sh checks.
  mkdir -p "$ROOT/build/android"
  docker cp pb:/work/chromium/src/out/android/apks/ProjectB.apk "$ROOT/build/android/content-unsigned.apk"
  git -C "$ROOT" rev-parse HEAD > "$ROOT/build/android/commit"
  # So do the unstripped copies of the APK's own libraries, which tools/symbolize.py reads to
  # name a crash report's frames: the next build replaces them, and Dev 0.3.15-dev.202612020849
  # lost its own that way, to a build that took the container after the release's.
  rm -rf "$ROOT/build/android/lib.unstripped" && mkdir -p "$ROOT/build/android/lib.unstripped"
  libs=$(unzip -Z1 "$ROOT/build/android/content-unsigned.apk" 'lib/arm64-v8a/*.so' | sed 's#.*/##' | tr '\n' ' ')
  # The Mac's tar stops reading at the archive's end marker, before the container's tar has
  # written its last record's padding: drain the rest, or that tar dies of SIGPIPE and, under
  # pipefail and set -e, build.sh with it (exit 141 after a good build: gate-vr, desktop-site).
  docker exec pb sh -c "cd /work/chromium/src/out/android/lib.unstripped && for l in $libs; do [ -f \$l ] && echo \$l; done | tar -c -T -" |
    { tar -x -C "$ROOT/build/android/lib.unstripped"; s=$?; cat >/dev/null; exit $s; }
  [ -f "$ROOT/build/android/lib.unstripped/libproject_b_content.so" ] ||
    { echo "RESULT=failed no unstripped libproject_b_content.so came out with the APK"; exit 1; }
  echo "=== the APK is $ROOT/build/android/content-unsigned.apk; tools/package.sh android signs it"
  echo "RESULT=ok $(date '+%F %T')"
  exit 0
fi
# One build at a time: every build re-points chromium/src/project_b at its own checkout and
# shares out/, so build.sh holds out/.pb-build.lock for its whole run. A caller that already
# holds it around several builds (the release) says so with PB_BUILD_LOCKED=1.
# MACHINE_ONLY=1 stops after the machine check, which needs no lock: chromium-upgrade.sh runs
# it before it moves the tree.
MACHINE_ONLY=${MACHINE_ONLY:-0}
if [ "${PB_BUILD_LOCKED:-}" != 1 ] && [ "$MACHINE_ONLY" != 1 ]; then
  mkdir -p "$SRC/out"
  exec python3 -I -c 'import fcntl, os, sys
f = open(sys.argv[1], "a")
fcntl.flock(f, fcntl.LOCK_EX)
os.set_inheritable(f.fileno(), True)
os.environ["PB_BUILD_LOCKED"] = "1"
os.execv("/bin/bash", ["/bin/bash"] + sys.argv[2:])' "$SRC/out/.pb-build.lock" "$0" "$@"
fi
OUT=${OUT:-out/pb}
RELEASE=${RELEASE:-0}
export WITHOUT=${WITHOUT:-}
TARGETS=${TARGETS:-project_b project_b_helper chrome_crashpad_handler}
PB_REMOTE=${PB_REMOTE:-localhost:8980}
# How many compiles wait at the server at once. Siso's own default suits a fleet of
# thousands of workers; against one Mac, steps at the back of the queue time out.
PB_REMOTE_JOBS=${PB_REMOTE_JOBS:-60}

# depot_tools goes in front of the caller's PATH; everything else (node, go...) stays.
export PATH=$ROOT/depot_tools:$PATH
export PYTHONUNBUFFERED=1 DEPOT_TOOLS_UPDATE=0
# grit reads translations in forked workers since 160, and on this Mac a forked worker can
# wait for ever on a lock its parent held: five grit steps slept for six hours (2026-12-13).
export GRIT_DISABLE_MULTIPROCESSING=1

# Failures we have met, as "text in the output|what to do". When a step fails, its output
# is matched against these and each hit is printed with its fix. Add a line whenever a new
# one turns up.
KNOWN_FAILURES='missing Metal Toolchain|xcodebuild -downloadComponent MetalToolchain (or Xcode > Settings > Components)
Symbol not found: _XPCTypeBool|Xcode components are stale for this macOS: sudo xcodebuild -runFirstLaunch
Error loading required libraries|Xcode components are stale for this macOS: sudo xcodebuild -runFirstLaunch
agreed to the Xcode|accept the Xcode license: sudo xcodebuild -license accept
xcrun: error: unable to lookup item|xcrun cannot see the SDK: check xcode-select -p, then sudo xcodebuild -runFirstLaunch
SDKSettings.plist|xcrun cannot see the SDK: check xcode-select -p, then sudo xcodebuild -runFirstLaunch
No space left on device|the disk is full: free space (the first build needs about 100 GB)
go: command not found|gn cannot find Go: check project_b_go in out/pb/args.gn
no such file or directory: '"'"'/opt/homebrew/bin/go|gn is using the default Go path: re-run tools/build.sh so it writes project_b_go
requires go >=|Go is older than core/go.mod asks for: install a newer Go from go.dev/dl
hook table is|hook tables differ: python3 tools/gen_hooks.py, then rebuild
Too many open files|raise the file limit: ulimit -n 10240, then re-run
/Users/Shared/pb-rbe/toolchains|the remote build server lacks this checkout'"'"'s clang: tools/remote/toolchain.sh (PB_RBE_SSH=local when the server is this Mac)
remote exec timeout|remote compiles waited too long at the server: lower PB_REMOTE_JOBS, or PB_REMOTE=off'

# explain FILE prints the fix for each known failure found in FILE.
explain() {
  local hits=0 pattern fix
  [ -s "$1" ] || return
  while IFS='|' read -r pattern fix; do
    if grep -qF -- "$pattern" "$1"; then
      [ "$hits" -eq 0 ] && echo "=== known failure(s):"
      echo "  - $pattern"
      echo "    fix: $fix"
      hits=$((hits + 1))
    fi
  done <<< "$KNOWN_FAILURES"
  [ "$hits" -eq 0 ] && echo "=== not a known failure; add it to KNOWN_FAILURES in tools/build.sh once solved"
}

# Check the machine first and report every problem at once, each with its fix, rather
# than failing an hour in or deep inside gn.
echo "=== $(date '+%F %T') check the machine"
PROBLEMS=0
problem() { echo "  FAIL $1"; echo "       fix: $2"; PROBLEMS=$((PROBLEMS + 1)); }
ok() { echo "  ok   $1"; }

if NODE=$(command -v node); then ok "node $(node --version) at $NODE"
else problem "node is not on PATH" "brew install node, then open a new terminal"; fi

if [ -d "$ROOT/shell/node_modules" ]; then ok "shell dependencies installed"
else problem "shell/node_modules is missing" "(cd shell && npm install)"; fi

if GO=$(command -v go); then
  GO_HAVE=$(go env GOVERSION | sed 's/^go//')
  GO_WANT=$(awk '$1 == "go" { print $2 }' "$ROOT/core/go.mod")
  if [ "$(printf '%s\n%s\n' "$GO_WANT" "$GO_HAVE" | sort -V | head -1)" = "$GO_WANT" ]; then
    ok "go $GO_HAVE at $GO (core/go.mod wants $GO_WANT)"
  else
    problem "go $GO_HAVE at $GO is older than the $GO_WANT core/go.mod wants" \
            "install the latest Go from https://go.dev/dl"
  fi
else problem "go is not on PATH" "brew install go, or add /usr/local/go/bin to PATH"; fi

if [ -d "$SRC" ] && [ -x "$ROOT/depot_tools/gn" ]; then
  ok "chromium and depot_tools present"
  # CHROMIUM_VERSION is the one place the version is written; the tree must be at it.
  TREE_HAVE=$(sed -n 's/^[A-Z]*=//p' "$SRC/chrome/VERSION" | paste -sd. -)
  TREE_WANT=$(tr -d '[:space:]' < "$ROOT/CHROMIUM_VERSION")
  if [ "$MACHINE_ONLY" = 1 ]; then ok "chromium/src is at $TREE_HAVE"
  elif [ "$TREE_HAVE" = "$TREE_WANT" ]; then ok "chromium/src is at $TREE_WANT"
  else problem "chromium/src is $TREE_HAVE, CHROMIUM_VERSION is $TREE_WANT" "tools/chromium-upgrade.sh, or tools/fetch-chromium.sh"; fi
else problem "chromium/src or depot_tools is missing" "tools/fetch-chromium.sh"; fi

DEV_DIR=$(xcode-select -p 2>/dev/null)
case "$DEV_DIR" in
  *.app/Contents/Developer) ok "xcode-select points at $DEV_DIR" ;;
  *) problem "xcode-select points at '${DEV_DIR:-nothing}', not the full Xcode app" \
             "install Xcode, then sudo xcode-select -s /Applications/Xcode.app" ;;
esac

if xcodebuild -checkFirstLaunchStatus >/dev/null 2>&1; then ok "Xcode's first-launch setup is done"
else problem "Xcode's system components are missing or out of date for this macOS" \
             "sudo xcodebuild -runFirstLaunch (and sudo xcodebuild -license accept if asked)"; fi

if xcodebuild -license check >/dev/null 2>&1; then ok "Xcode license accepted"
else problem "the Xcode license has not been accepted" "sudo xcodebuild -license accept"; fi

if SDK=$(xcrun -sdk macosx --show-sdk-path 2>/dev/null); then ok "macOS SDK at $SDK"
else problem "xcrun can't find the macOS SDK" \
             "fix the Xcode items above; if they pass, open Xcode once or reinstall it"; fi

# Xcode 26 ships the Metal compiler separately; ANGLE's shaders need it.
if xcrun -sdk macosx metal --version >/dev/null 2>&1; then ok "Metal toolchain installed"
else problem "the Metal toolchain is missing (ANGLE compiles its shaders with it)" \
             "xcodebuild -downloadComponent MetalToolchain"; fi

# Disk space is only reported: a first build fills about 100 GB, later ones little.
if [ -d "$SRC/$OUT/obj" ]; then NEED_GB=20; else NEED_GB=100; fi
FREE_GB=$(df -g "$ROOT" | awk 'NR == 2 { print $4 }')
if [ "$FREE_GB" -ge "$NEED_GB" ]; then ok "$FREE_GB GB free (this build needs about $NEED_GB)"
else echo "  warn only $FREE_GB GB free; this build needs about $NEED_GB GB"; fi

if [ "$PROBLEMS" -gt 0 ]; then
  echo "RESULT=failed machine: $PROBLEMS problem(s) above"
  exit 1
fi
[ "$MACHINE_ONLY" = 1 ] && { echo "RESULT=ok machine"; exit 0; }

echo "=== $(date '+%F %T') expose the repo to GN, with no upstream edits"
# Absolute links to this checkout: a worktree reaches chromium through a link to the main
# checkout's, so a relative link would resolve to the main checkout's files instead.
mkdir -p "$SRC/project_b"
ln -sfn "$ROOT/engine" "$SRC/project_b/engine"
ln -sfn "$ROOT/core" "$SRC/project_b/core"
ln -sfn "$ROOT/browserdata" "$SRC/project_b/browserdata"
ln -sfn "$ROOT/oskit" "$SRC/project_b/oskit"
ln -sfn "$ROOT/shell" "$SRC/project_b/shell"

# Our patches to Chromium, each with its reason in docs/chromium-upgrade.md ("Our patches").
# A fetch or gclient sync puts Chromium's own files back, so every build puts them in again.
echo "=== $(date '+%F %T') Chromium patches (tools/chromium-patches)"
for P in "$ROOT"/tools/chromium-patches/*.patch; do
  if git -C "$SRC" apply --reverse --check "$P" 2>/dev/null; then echo "  in   ${P##*/}"
  elif git -C "$SRC" apply "$P"; then echo "  put  ${P##*/}"
  else echo "RESULT=failed patch ${P##*/} no longer applies: docs/chromium-upgrade.md, \"Our patches\""; exit 1; fi
done

cd "$SRC" || exit 1
mkdir -p "$OUT"
# $OUT/.pb-tree names the checkout $OUT was last built from. Ninja goes by mtimes, so after
# another checkout's build every file it changed has outputs newer than ours and would be
# kept. When the name differs, touch our sources so all of project_b rebuilds from this tree.
# Any script that builds another checkout into a shared out dir writes its own path here.
if [ "$(cat "$OUT/.pb-tree" 2>/dev/null)" != "$ROOT" ]; then
  echo "  last built from $(cat "$OUT/.pb-tree" 2>/dev/null || echo nothing recorded); rebuilding project_b from $ROOT"
  # Only files there now: touching one a branch deletes would make it again, empty.
  (cd "$ROOT" && git ls-files -z engine core browserdata oskit shell | xargs -0 touch -c)
fi
echo "$ROOT" > "$OUT/.pb-tree"
# use_clang_modules: from Chromium 158 siso refuses a remote compile of a clang module, whose
# depfile names the worker's own clang folder ("request is not relocatable"); with modules
# off every compile is an ordinary one, local and remote alike.
cat > "$OUT/args.gn" <<ARGS
is_debug = false
is_component_build = false
symbol_level = 0
blink_symbol_level = 0
v8_symbol_level = 0
use_remoteexec = false
use_siso = true
target_cpu = "arm64"
root_extra_deps = [ "//project_b/engine" ]
proprietary_codecs = true
ffmpeg_branding = "Chrome"
project_b_go = "$GO"
project_b_node = "$NODE"
use_clang_modules = false
ARGS
if [ "$RELEASE" = 1 ]; then
  cat >> "$OUT/args.gn" <<ARGS
is_official_build = true
chrome_pgo_phase = 0
enable_dsyms = false
ARGS
else
  echo "is_official_build = false" >> "$OUT/args.gn"
fi
echo "project_b_without = \"$WITHOUT\"" >> "$OUT/args.gn"

echo "=== $(date '+%F %T') gn gen"
gn gen "$OUT" 2>&1 | tee "$OUT/gn.log"
[ "${PIPESTATUS[0]}" -eq 0 ] || { explain "$OUT/gn.log"; echo "RESULT=failed gn"; exit 1; }

REMOTE_HOST=${PB_REMOTE%:*}
REMOTE_PORT=${PB_REMOTE##*:}
if [ "$PB_REMOTE" != off ] && nc -z -G 3 "$REMOTE_HOST" "$REMOTE_PORT" 2>/dev/null; then
  # Siso directly, not autoninja: args.gn keeps use_remoteexec off, so the compile
  # commands match a local build exactly, and tools/remote/siso/main.star chooses what
  # runs remotely (only compiles). autoninja would force offline mode for such a build.
  echo "=== $(date '+%F %T') build $TARGETS, compiles on the remote build server at $PB_REMOTE"
  START=$(date +%s)
  "$SRC/third_party/siso/cipd/siso" ninja -C "$OUT" -k 0 \
    -load "$ROOT/tools/remote/siso/main.star" \
    -reapi_address "$PB_REMOTE" -reapi_insecure -reapi_instance default_instance -project "" \
    -remote_jobs "$PB_REMOTE_JOBS" \
    $TARGETS
  RC=$?
else
  [ "$PB_REMOTE" = off ] || echo "  (no remote build server answers at $PB_REMOTE; building here)"
  echo "=== $(date '+%F %T') build $TARGETS"
  START=$(date +%s)
  autoninja -C "$OUT" -k 0 $TARGETS
  RC=$?
fi
echo "=== $(date '+%F %T') build rc=$RC in $(( $(date +%s) - START ))s"
if [ "$RC" -ne 0 ]; then
  # siso keeps every failed step's output here, so the build's own output stays as it is.
  FAILED=$(grep -c '^FAILED:' "$OUT/siso_output" 2>/dev/null)
  echo "=== ${FAILED:-0} failed step(s); their output is in $SRC/$OUT/siso_output"
  explain "$OUT/siso_output"
  echo "RESULT=failed build"
  exit 1
fi

ls -la "$OUT/project_b" "$OUT/project_b_helper" "$OUT/libproject_b_content.dylib" 2>/dev/null

# $OUT is shared by every checkout, and the next build from any of them replaces what is in
# it. So, still under the lock, the app this checkout built is copied to build/<out dir's
# name>/ in the checkout, as APFS clones, which cost no time or space. Run and test that copy:
# the test tools default to build/pb/project_b.
APP_COPY=$ROOT/build/$(basename "$OUT")
rm -rf "$APP_COPY" && mkdir -p "$APP_COPY"
cp -c "$OUT/project_b" "$OUT/project_b_helper" "$OUT/libproject_b_content.dylib" "$OUT/libpbblock.dylib" "$OUT/libpbtranslate.dylib" \
      "$OUT/project_b.pak" "$OUT/icudtl.dat" "$OUT/snapshot_blob.bin" "$OUT"/v8_context_snapshot.*.bin \
      "$OUT/libEGL.dylib" "$OUT/libGLESv2.dylib" "$OUT/libvk_swiftshader.dylib" "$OUT/libvulkan.dylib" \
      "$OUT/vk_swiftshader_icd.json" "$APP_COPY/" || { echo "RESULT=failed copy to $APP_COPY"; exit 1; }
# Chromium's crash reporter's handler, in Helpers beside the binary, where crashpad looks for it
# when the app runs from a build folder (docs/crash-and-error-reports.md).
mkdir -p "$APP_COPY/Helpers" && cp -c "$OUT/chrome_crashpad_handler" "$APP_COPY/Helpers/" ||
  { echo "RESULT=failed copy of the crash handler to $APP_COPY"; exit 1; }
# The commit it was built from, which tools/package.sh checks against the checkout's.
git -C "$ROOT" rev-parse HEAD > "$APP_COPY/commit"
echo "=== the app is $APP_COPY/project_b"
echo "RESULT=ok $(date '+%F %T')"
