#!/bin/bash
# Runs the tests, a group at a time. The groups differ in what they need, not in what they test:
#
#   tools/test.sh mock      Go's own tests, and the shells in a browser on the mock engine:
#                           the contract every shell keeps, and each one's own tests.
#                           Needs Go and `npm install`. No Chromium build, runs anywhere.
#   tools/test.sh engine    The engine's own C++ tests. Needs them built:
#                           TARGETS=project_b/engine:computer_request_test tools/build.sh
#   tools/test.sh app       The real app through its driver and through ChromeDriver.
#                           Needs the build, or PB_BIN, and ChromeDriver. No display.
#   tools/test.sh quit      The real app downloads a file and quits, and must end cleanly.
#                           Needs what the app group needs.
#   tools/test.sh basics    One check per area of the whole-browser checklist, on the real
#                           app. Most fail today, on purpose: the result is a map of what
#                           isn't built. Needs what the app group needs. Not part of a release.
#   tools/test.sh screen    The real app in a person's desktop session: full screen, copy and
#                           paste, and first paint in the real window.
#                           NEEDS A PERSON LOGGED IN at this Mac's screen, with it unlocked,
#                           and deskrig allowed to record the screen.
#   tools/test.sh vm        Real clicks, drags and keys in the macOS VM, on build/project-b.dmg
#                           or PB_DMG (a path or URL): tools/vm/run.sh starts the VM, installs
#                           it, checks and stops the VM again. Known bugs don't fail it.
#                           NEEDS A PERSON to have logged in at this Mac's desktop once since
#                           it booted.
#   tools/test.sh android   The Android app on each emulator, one after another: Android 10,
#                           14, 16 with 16 KB pages, and 17 (the amarit units in EMULATORS).
#                           Starts each that isn't running and stops it after. Needs the APK,
#                           or PB_APK; EMULATORS names fewer, as unit:port.
#
# The tests follow the build flags (core/flags/registry.json) as tools/build.sh does: all
# in unless WITHOUT names them. With extensions in, mock and app add Go's tests with the
# tag, the extension UI on the mock engine's fake runtime, and the real app installing
# from the mock store in a new profile, and running none of it with the Extensions flag
# off. They need tools/fetch-extensions.sh and tools/pack-test-extension.py to have filled
# .tools/extensions/. WITHOUT=extensions tests a build made without them (PB_BIN), and app
# checks that it has no extension code in it.
#
# Several groups can be named at once. A test that lacks what it needs says so and doesn't
# run; a group that does ends the run there, after the results so far, with exit 2. Each test
# prints ok or FAIL per check; the end is one line per test: passed, FAILED or DID NOT RUN.
# Exit 1 if any failed. docs/testing.md,
# "Running the tests", says how to get each need.
set -u
cd "$(dirname "$0")/.."

export WITHOUT=${WITHOUT:-}
# The build flags this run has, comma-separated: Go's build tags.
BUILT=$(python3 -c 'import json, os, sys
out = set(filter(None, os.environ["WITHOUT"].split(",")))
print(",".join(f["id"] for f in json.load(open("core/flags/registry.json")) if f.get("build") and f["id"] not in out))')
built() { case ",$BUILT," in *",$1,"*) return 0 ;; esac; return 1; }
BIN=${PB_BIN:-build/pb/project_b}
APK=${PB_APK:-build/android/project-b-content.apk}
ADB="$HOME/Library/Android/sdk/platform-tools/adb"
# Each emulator the android group runs on, as its amarit unit and its adb port.
EMULATORS=${EMULATORS:-project-b-emu-29:5604 project-b-emu:5600 project-b-emu-16k:5602 project-b-emu-37:5606}
VM_PYTHON=$HOME/PW_TOOLS/macos-vm/venv/bin/python
SUMMARY=""
FAILED=0
DID_NOT_RUN=0

# Each test's result, its log, and the app's memory and CPU while it ran go to the run's
# folder (tools/results.py, docs/testing.md), unless PB_RESULTS=off. One run per call to this
# script, unless PB_RUN names one already, so several calls can share it.
export PB_RUN=${PB_RUN:-$(date -u +%Y%m%dT%H%M%SZ)-$(echo "$*" | tr ' ' '-')}
run() {
    local name=$1
    shift
    printf '\n=== %s\n' "$name"
    local said code
    said=$(mktemp)
    if [ "${PB_RESULTS:-}" = off ]; then
        "$@" | tee "$said"
    else
        python3 tools/results.py run --group "$GROUP" --name "$name" -- "$@" | tee "$said"
    fi
    code=${PIPESTATUS[0]}
    # A shell test passes only when it reached its end and said so: each ends on "all passed"
    # (lib.done), so one that stopped early or never loaded can't pass on its exit alone.
    case " $* " in *" node shell/e2e/"*)
        if [ $code = 0 ] && ! grep -v '^[[:space:]]*$' "$said" | tail -1 | grep -q 'all passed$'; then
            echo "FAIL the test ended without its \"all passed\" line"
            code=1
        fi ;;
    esac
    rm -f "$said"
    case $code in
        0) SUMMARY="$SUMMARY"$'\n'"passed       $name" ;;
        2) SUMMARY="$SUMMARY"$'\n'"DID NOT RUN  $name"; DID_NOT_RUN=2 ;;
        *) SUMMARY="$SUMMARY"$'\n'"FAILED       $name"; FAILED=1 ;;
    esac
}

# A group that can't go on ends the run, but says first how the tests before it went: a
# mock without the extensions store stopped after the shells' tests and hid a FAILED one
# (arshell's, 2026-12-02), as its exit 2 skipped the summary.
cannot() {
    echo "can't run the $1 group: $2" >&2
    echo "$SUMMARY"$'\n'"DID NOT RUN  the rest of the $1 group: $2"
    [ $FAILED = 1 ] && exit 1
    exit 2
}

need_store() {
    [ -f .tools/extensions/catalogue.json ] || cannot "$1" "no mock store in .tools/extensions. Run tools/fetch-extensions.sh and tools/pack-test-extension.py."
}

# ChromeDriver for the app's Chromium: each checkout keeps its own in .tools, and a move of the
# shared tree leaves it at the old version (155's against 158, 2026-11-24).
need_driver() {
    have=$(.tools/chromedriver/chromedriver-mac-arm64/chromedriver --version 2>/dev/null | awk '{print $2}' | cut -d. -f1)
    want=$(cut -d. -f1 CHROMIUM_VERSION)
    [ -n "$have" ] || cannot "$1" "no ChromeDriver in .tools/chromedriver. Run tools/fetch-test-tools.sh."
    [ "$have" = "$want" ] || cannot "$1" "ChromeDriver in .tools is $have, the app's Chromium is $want. Run tools/fetch-test-tools.sh."
}

need_go() {
    command -v go >/dev/null || cannot "$1" "go is not on PATH. Install it from go.dev/dl, or add /usr/local/go/bin to PATH."
}

need_app() {
    [ -x "$BIN" ] || cannot "$1" "no app at $BIN. Build it with tools/build.sh, or point PB_BIN at a project_b binary."
}

mock() {
    [ -d shell/node_modules ] || cannot mock "run \`npm install\` in shell/ first."
    need_go mock
    # Not core/perf's timing test: it holds wall-clock times to limits, and a mock mostly runs
    # beside other work on the same Mac. A plain go test and a gate's own Go step run it.
    local quiet='^TestABigProfileIsAsQuick$'
    # Under the race detector, here and in the run with what's built in: two goroutines on one
    # value with nothing between fail the step, in the app or in a test (docs/fragility.md, the
    # 57 races).
    run "Go managers, under the race detector" go -C core test -race -tags sqlite_fts5 -skip "$quiet" ./...
    run "reading other browsers" go -C browserdata test ./...
    run "the homepage's demo builds for the browser (core/cmd/webdemo, GOOS=js)" env GOOS=js GOARCH=wasm go -C core build -tags sqlite_fts5 -o /dev/null ./cmd/webdemo
    run "README's diagram names the Chromium major in CHROMIUM_VERSION (docs/chromium-upgrade.md)" python3 -c 'import sys; m = open("CHROMIUM_VERSION").read().split(".")[0]; ok = f"Chromium {m} content" in open("README.md").read(); print("ok   README names Chromium " + m if ok else "FAIL README.md doesn\x27t say Chromium " + m + " content"); sys.exit(0 if ok else 1)'
    run "our resource paks hold all content_shell's (engine/paks.gni, docs/chromium-upgrade.md)" python3 tools/pak_check.py
    run "the OS's capabilities (oskit)" go -C oskit test ./...
    run "everything the app ships has its licence on the page (tools/licences.py, docs/licences.md)" python3 tools/licences.py --check
    run "and the check of it fails for each way one can be missing (tools/licences_test.py)" python3 tools/licences_test.py
    run "the blocking lists' publisher (tools/lists, docs/blocking.md)" go -C tools/lists test ./...
    run "the blocker's library, libpbblock's C interface and a snapshot across a swap (core/blocking/lib)" sh -c 'cd core/blocking/lib && PATH="$HOME/.cargo/bin:$PATH" cargo test --locked'
    run "the blocking lists against Brave's catalogue (tools/lists-vs-brave.py)" python3 -I tools/lists/lists_vs_brave_test.py
    run "the lists release keeps a list one run after its manifest (tools/lists/prune.sh)" tools/lists/prune_test.sh
    run "two of the blocker's scripts in one page each keep their own state (tools/lists/own-state.mjs)" node tools/lists/own_state_test.mjs
    run "the translation models' mirror (tools/translatemodels, docs/translate.md)" go -C tools/translatemodels test ./...
    [ -n "$BUILT" ] && run "Go managers, with $BUILT, under the race detector" go -C core test -race -tags "sqlite_fts5,$BUILT" -skip "$quiet" ./...
    run "Go's core passes go vet as Android builds it (tools/vet-android.sh)" tools/vet-android.sh "sqlite_fts5${BUILT:+,$BUILT}"
    run "every action a person can take has a test (docs/action-coverage.md)" python3 tools/action_coverage.py --check
    run "docs/screens.md is the screen catalogue's (shell/e2e/screens.json, tools/screens_doc.py)" python3 tools/screens_doc.py --check
    run "the Chromium bump tools read every platform's #if (docs/chromium-upgrade.md)" python3 tools/platform_methods_test.py
    run "memory crossing between Go and the adapter goes back to its own allocator (tools/abi_frees.py)" python3 tools/abi_frees.py
    run "the Mac's floating video: its controls over a white video, and where a press resizes it (docs/popout-video.md)" python3 -I tools/video_window_test.py
    run "Go's code is gofmt-clean in core, oskit and browserdata" sh -c 'f=$(gofmt -l core oskit browserdata | grep -v /vendor/); [ -z "$f" ] && echo "ok   gofmt is clean" || { echo "FAIL gofmt would change:"; echo "$f"; exit 1; }'
    run "our libraries' own sources rebuild when their bytes change, whatever their file times (engine/build_go.py's mirror)" python3 -I engine/build_go_test.py
    run "a Dev publish keeps the Dev build before it, and a rollback moves only Dev (docs/releasing.md)" python3 tools/release_versions_test.py
    run "the drivers' test certificates: each test name presents its own, and the phone's proxy tunnels only those names (tools/test_certs.py)" python3 -I tools/test_certs.py
    run "Chromium's own location lookup, which asks Google, has no network in our app (docs/location.md)" python3 tools/location_lookup.py
    run "and the check of it names each way it could get one (tools/location_lookup.py)" python3 -I tools/location_lookup_test.py
    run "the net log reader names each host the engine reached that nobody allowed (tools/net_hosts.py)" python3 -I tools/net_hosts_test.py
    run "a crash of the app's processes on a phone fails the Android driver's run (tools/go_panics.py)" python3 tools/go_panics_test.py
    run "the Android driver tells the shell's renderer from a page's by which started first (tools/drive_android.py)" python3 tools/renderer_order_test.py
    run "the Android driver tells an item TalkBack says once more from a menu opened again and from the page behind (tools/drive_android.py)" python3 tools/talkback_said_test.py
    run "the field matching built into the form script is the one recorded (docs/password-autofill.md, Detection)" tools/form-matching.sh check
    run "build the shell" npm --prefix shell run build
    run "every wait for --motion reads the built CSS's .1s as 100ms (shell/src/ui/motion.js)" node tools/motion_read_check.mjs
    run "the boxes over a page while a tab is dragged, at every size (shell/src/sdk/splitBoxes.js)" node tools/split_boxes_check.mjs
    run "the shell on the mock engine" node shell/e2e/first-app.cjs
    run "the homepage is readable with the demo's core held back, failing or late (core/cmd/webdemo)" node shell/e2e/homepage-first.cjs
    run "a shell with nothing moving asks for no frames" node shell/e2e/quiet-frames.cjs
    run "the region outlines on the mock engine" node shell/e2e/outlines.cjs
    run "the shell following the window's size on Android, on the mock engine" node shell/e2e/large-screens.cjs
    run "every shell's bars keep their controls apart at every width" node shell/e2e/toolbar-fit.cjs
    run "a long panel stays inside the window and scrolls, in every shell" node shell/e2e/panels-scroll.cjs
    run "a tab's sound mark, the button or the badge, at every width" node shell/e2e/sound-mark.cjs
    run "the sound of tabs in a closed folder or group" node shell/e2e/closed-sound.cjs
    run "our pages grow with Android's font size, with nothing cut off" node shell/e2e/font-scale.cjs
    run "the welcome on the mock engine" node shell/e2e/welcome.cjs
    run "bringing things over from other browsers, on the mock engine" node shell/e2e/imports.cjs
    # What every shell does, for each shell in the registry, and each shell's own tests.
    for id in $(python3 -c 'import json; print(" ".join(s["id"] for s in json.load(open("core/shells/registry.json")) if not s.get("native")))'); do
        run "the $id shell keeps the shells' contract" node shell/e2e/shell-contract.cjs "$id"
    done
    for test in shell/e2e/shells/*.cjs; do
        [ -e "$test" ] || continue
        run "the $(basename "$test" .cjs) shell's own tests" node "$test"
    done
    run "the history and bookmarks pages on the mock engine" node shell/e2e/pages.cjs
    run "the history, bookmarks and downloads pages in a narrow window" node shell/e2e/pages-narrow.cjs
    run "a profile of years keeps every page quick, on a desktop and a phone (docs/benchmarks.md)" node shell/e2e/big-profile.cjs
    run "the settings page on the mock engine" node shell/e2e/settings.cjs
    run "Settings in a narrow window, on the mock engine" node shell/e2e/settings-narrow.cjs
    run "Settings' Sync against a sync server, on the mock engine" node shell/e2e/sync.cjs
    run "the picker on the mock engine" node shell/e2e/picker.cjs
    run "the crash report on the mock engine" node shell/e2e/crash-report.cjs
    run "the menu bar off the Mac, on the mock engine as Linux" node shell/e2e/menu-bar.cjs
    run "a download's details, on the desktop and a phone" node shell/e2e/download-details.cjs
    run "sleeping tabs, the task manager and their setting, in Standard and Curve" node shell/e2e/sleeping-tabs.cjs
    run "the Video downloader spark finds a page's streams (docs/video-streams.md)" node shell/e2e/video-downloader.cjs
    run "a page's camera and microphone when the OS says no, in Standard, Curve and a phone" node shell/e2e/media-permissions.cjs
    run "a site's question takes no press in its first half second, in every shell" node shell/e2e/question-wait.cjs
    run "a page's dialog and a passkey's card keep the keyboard when the page is pressed as they open, in every desktop shell" node shell/e2e/page-dialog-keys.cjs
    run "renaming a tab: its dialog in every desktop shell, the tab menus and the phone's card menu" node shell/e2e/rename-tab.cjs
    run "Copy Address in every desktop shell, and the words that say so" node shell/e2e/copy-address.cjs
    run "actions typed by name in the address field, in every web shell" node shell/e2e/typed-actions.cjs
    run "a warning's Details: Open anyway behind it, in place, after its half second, in every shell" node shell/e2e/notice-details.cjs
    run "translating a page on the desktop: the 文A button, its panel, the page menu, the site row and Settings' Languages (docs/translate.md)" node shell/e2e/translate.cjs
    run "translating a page on a phone: the card, the menu sheet and the site sheet (docs/translate.md)" node shell/e2e/translate-mobile.cjs
    run "a picture behind the new tab and its panel, in every shell (docs/wallpapers.md)" node shell/e2e/background.cjs
    run "the scene behind the bars too, with its blur and tint, in every shell (docs/wallpapers.md)" node shell/e2e/behind.cjs
    run "a site's certificate on the desktop: the site panel's Certificate row and view, a failed one's notice, a wrong clock and a wrong host (docs/cert-error-page.md)" node shell/e2e/certificate.cjs
    run "a finger on ⋮ and on the tab count while the address is edited, in the Mobile shell" node shell/e2e/press-opens-mobile.cjs
    run "a site's certificate on a phone: the site sheet's row, the certificate's sheet and the notices (docs/cert-error-page.md)" node shell/e2e/certificate-mobile.cjs
    run "View certificate in Curve: the certificate that failed over its notice (docs/cert-error-page.md)" node shell/e2e/certificate-shells.cjs arshell
    run "View certificate in Minimal: the certificate that failed over its notice (docs/cert-error-page.md)" node shell/e2e/certificate-shells.cjs mnshell
    run "a download of a file the list has already asks first, in every shell" node shell/e2e/download-again.cjs
    run "a passkey request's steps, on every desktop shell" node shell/e2e/passkeys.cjs
    run "Settings' Passkeys, on the mock engine" node shell/e2e/passkey-settings.cjs
    run "Scan QR code on a phone, and a computer's passkey request in its sheet, in the Mobile shell on the mock engine" node shell/e2e/scan-mobile.cjs
    run "installed sites: the question, an app's window and Settings' Apps, on the mock engine" node shell/e2e/web-apps.cjs
    run "Settings' Passwords, on the mock engine" node shell/e2e/password-settings.cjs
    run "filling a saved login, in the Standard shell on the mock engine" node shell/e2e/password-fill.cjs
    run "filling a saved login on a phone, in the Mobile shell on the mock engine" node shell/e2e/password-fill-mobile.cjs
    run "saving a password, in the Standard shell on the mock engine" node shell/e2e/password-save.cjs
    run "saving a password on a phone, in the Mobile shell on the mock engine" node shell/e2e/password-save-mobile.cjs
    run "generating a password, in the Standard shell on the mock engine" node shell/e2e/password-generate.cjs
    run "generating a password on a phone, in the Mobile shell on the mock engine" node shell/e2e/password-generate-mobile.cjs
    run "the key with the site's count and its panel of saved passwords, in the Standard shell on the mock engine" node shell/e2e/site-passwords.cjs
    run "the site's saved passwords on a phone, from the site sheet, in the Mobile shell on the mock engine" node shell/e2e/site-passwords-mobile.cjs
    run "the form script, in a page of its own" node shell/e2e/form-script.cjs
    run "the form rules' test bench: pwlab and its extension in a real Chromium" node shell/e2e/form-lab.cjs
    run "a ready release's notice and Settings' About, on the desktop and a phone" node shell/e2e/update-notice.cjs
    run "release notes show each platform its own lines" node shell/e2e/platform-notes.cjs
    run "Curve's words read on every Space's colour, in light and dark" node shell/e2e/curve-tones.cjs
    built extensions || return
    need_store mock
    run "extensions on the mock engine" node shell/e2e/extensions.cjs
    run "an extension whose update asks for more, on every desktop shell" node shell/e2e/extension-updates.cjs
    run "an extension that doesn't fully work here, on every desktop shell" node shell/e2e/extension-partly.cjs
    run "an extension the store took down, on every desktop shell" node shell/e2e/extension-marked.cjs
    run "extensions' items in a page's menu, on every desktop shell" node shell/e2e/extension-menus.cjs
    run "extensions on a phone, in the Mobile shell on the mock engine" node shell/e2e/extensions-mobile.cjs
}

engine() {
    local test=chromium/src/out/pb/computer_request_test
    [ -x "$test" ] || cannot engine "no $test. Build it: TARGETS=project_b/engine:computer_request_test tools/build.sh"
    run "a computer's passkey request, from its QR code to its answer (engine/browser/computer_request.cc)" "$test" --test-launcher-print-test-stdio=always --single-process-tests
}

app() {
    need_app app
    need_driver app
    built extensions && need_store app && need_go app
    run "the real app through its driver" python3 tools/drive_first_app.py
    run "the real app through ChromeDriver" python3 tools/drive_chromedriver.py
    # It puts an app of its own in ~/Applications, and takes it away.
    [ "$(uname)" != Darwin ] || run "a site installed as an app" env PB_BIN="$BIN" python3 tools/check_web_apps.py
    run "sleeping tabs and the task manager" env PB_BIN="$BIN" python3 tools/check_sleeping_tabs.py
    # Real pushes, through Google's service.
    [ "$(uname)" != Darwin ] || run "pushes to a site" env PB_BIN="$BIN" python3 tools/check_push.py
    if built extensions; then
        run "extensions in the real app" env PB_BIN="$BIN" python3 tools/drive_extensions.py
    else
        run "no extension code in the app" python3 tools/check_no_extensions.py "$BIN"
    fi
}

quit() {
    need_app quit
    run "quitting after a download" env PB_BIN="$BIN" python3 tools/check_quit_after_download.py
}

basics() {
    need_app basics
    run "the basics, one check per area" python3 tools/check_basics.py
}

screen() {
    need_app screen
    echo "The screen group NEEDS A PERSON LOGGED IN at this Mac's screen. The app's window will show there."
    python3 tools/on_screen.py || exit 2
    run "full screen on the real screen" python3 tools/on_screen.py python3 tools/check_full_screen.py
    run "copy and paste through the Mac's clipboard" python3 tools/on_screen.py python3 tools/check_clipboard.py
    run "first paint in the real window" python3 tools/on_screen.py python3 tools/check_first_paint.py
}

vm() {
    echo "The vm group NEEDS A PERSON to have logged in at this Mac's desktop once since it booted."
    [ -x "$VM_PYTHON" ] || cannot vm "no $VM_PYTHON, the Python with numpy that the VM's tools use. Run tools/vm/setup.sh once."
    run "real clicks in the macOS VM" tools/vm/run.sh "${PB_DMG:-build/project-b.dmg}"
}

android() {
    [ -f "$APK" ] || cannot android "no APK at $APK. Build it (docs/android.md), or point PB_APK at one."
    command -v amarit >/dev/null || cannot android "amarit is not on PATH: it starts the emulators."
    # Every emulator at once, side by side: each run has its own serial, output folder and
    # ports, and one after another took the release run 70 minutes, where the longest alone
    # takes 42. Each one's output goes to its own log and is printed whole once all are done.
    local logs=build/android-drive-content emulator
    mkdir -p "$logs"
    for emulator in $EMULATORS; do
        (
            unit=${emulator%%:*} serial=emulator-${emulator##*:} started=
            SUMMARY="" FAILED=0 DID_NOT_RUN=0
            # Started here, and so stopped after, only when amarit wasn't already running it:
            # adb can lose a running emulator for a moment (its server restarting), and
            # stopping that one took it from whoever else was using it.
            if ! amarit ls 2>/dev/null | grep -q "^$unit  *running"; then
                amarit start "$unit" >/dev/null || { run "the Android app on $unit" false; printf '%s' "$SUMMARY" > "$logs/$unit.summary"; exit; }
                started=1
            fi
            until [ "$($ADB -s "$serial" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ]; do /bin/sleep 2; done
            run "the Android app on $unit ($($ADB -s "$serial" shell getprop ro.build.version.release | tr -d '\r'))" \
                env PB_APK="$APK" ADB_SERIAL="$serial" OUT="$logs/$unit" python3 tools/drive_android.py
            [ -z "$started" ] || amarit stop "$unit" >/dev/null
            printf '%s' "$SUMMARY" > "$logs/$unit.summary"
        ) > "$logs/${emulator%%:*}.log" 2>&1 &
    done
    wait
    for emulator in $EMULATORS; do
        local unit=${emulator%%:*} said
        cat "$logs/$unit.log"
        said=$(cat "$logs/$unit.summary" 2>/dev/null) || said=$'\n'"FAILED       the Android app on $unit (no result)"
        SUMMARY="$SUMMARY$said"
        case $said in *FAILED*) FAILED=1 ;; esac
        case $said in *"DID NOT RUN"*) DID_NOT_RUN=2 ;; esac
        rm -f "$logs/$unit.summary"
    done
}

[ $# -gt 0 ] || { sed -n '2,/^set -u/p' "$0" | sed '$d' | cut -c3-; exit 2; }
for group in "$@"; do
    GROUP=$group
    case $group in
        mock | engine | app | quit | basics | screen | vm | android) $group ;;
        *) echo "no group called $group: mock, engine, app, quit, basics, screen, vm or android" >&2; exit 2 ;;
    esac
done
echo "$SUMMARY"
[ $FAILED = 1 ] && exit 1
exit $DID_NOT_RUN
