#!/bin/bash
# Restarts test emulators and checks each is usable: it boots, and the app starts with a working
# GPU. The Android 10 image now and then boots with its GPU broken, and the app then dies at start
# with "GPU process isn't usable"; that emulator is restarted again, up to three times.
# Their qemu grows over days of runs, so restart them after each release's Android group and
# daily (roles/tester.md). With the app not installed, the GPU goes unchecked, and it says so.
#
#   tools/restart-emulators.sh                          # the two release emulators
#   tools/restart-emulators.sh project-b-emu-16k:5602   # amarit unit:port, any number
set -u
ADB="$HOME/Library/Android/sdk/platform-tools/adb"
PACKAGE=dev.projectb.browser
[ $# -gt 0 ] || set -- project-b-emu-37:5606 project-b-emu-29:5604
for emulator in "$@"; do
    # A bare unit name made the serial emulator-<name>, and adb waited on it with no end.
    case $emulator in *:[0-9]*) ;; *) echo "$emulator: give it as unit:port, as project-b-emu-29:5604"; exit 2;; esac
done
status=0
for emulator in "$@"; do
    unit=${emulator%%:*} serial=emulator-${emulator##*:} ok=
    for attempt in 1 2 3; do
        amarit restart "$unit" >/dev/null || { echo "$unit: amarit can't restart it"; break; }
        sleep 20
        for _ in $(seq 1 90); do
            [ "$("$ADB" -s "$serial" shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] && break
            sleep 5
        done
        sleep 30   # the GPU is ready a while after boot says so
        # The keyboard's autocorrect off: it once turned a driver's typed "Sparks" into
        # "Spark's", and a search found nothing. Gboard keeps it in its preferences, as root.
        "$ADB" -s "$serial" root >/dev/null 2>&1; sleep 2
        prefs=/data/data/com.google.android.inputmethod.latin/shared_prefs/com.google.android.inputmethod.latin_preferences.xml
        "$ADB" -s "$serial" shell "[ -f $prefs ] && { grep -q auto_correction $prefs || sed -i 's|</map>|    <boolean name=\"auto_correction\" value=\"false\" />\n</map>|' $prefs; sed -i 's|name=\"auto_correction\" value=\"true\"|name=\"auto_correction\" value=\"false\"|' $prefs; am force-stop com.google.android.inputmethod.latin; }" >/dev/null 2>&1
        # Handwriting off. The emulator's touch screen calls itself a pen too, and with Android's
        # setting missing, which means on, the keyboard answered the first typing with its page
        # "Try out your stylus", over the app: every part that types failed (emu-16k, 2026-12-25).
        "$ADB" -s "$serial" shell settings put secure stylus_handwriting_enabled 0 >/dev/null 2>&1
        # Android's data warning off. The emulators' SIM counts 13 GB against a 2 GB warning, and
        # its "Data warning" heads-up came down over a page a minute after boot and took a driver's
        # tap on a tel: link (emu-37, 2026-12-05). The policy is read when Android's system process
        # starts, and one marked inferred is reset to the carrier's warning then, so it is marked
        # set and that process restarted to read it. Not the emulator: emu-16k boots from a
        # snapshot, which takes back the file. From Android 12 the file is binary XML (abx2xml).
        policy='f=/data/system/netpolicy.xml; if command -v abx2xml >/dev/null; then abx2xml $f -; else cat $f; fi'
        if "$ADB" -s "$serial" shell dumpsys netpolicy | grep -q 'warningBytes=[0-9]'; then
            "$ADB" -s "$serial" shell "t=/data/local/tmp/netpolicy; ($policy) | sed -e 's/warningBytes=\"[0-9]*\"/warningBytes=\"-1\"/g' -e 's/inferred=\"true\"/inferred=\"false\"/g' >\$t.xml && if command -v xml2abx >/dev/null; then xml2abx \$t.xml \$t.abx && cat \$t.abx >/data/system/netpolicy.xml; else cat \$t.xml >/data/system/netpolicy.xml; fi; rm -f \$t.xml \$t.abx; kill \$(pidof system_server)" >/dev/null 2>&1
            for _ in $(seq 1 36); do
                sleep 5
                "$ADB" -s "$serial" shell dumpsys netpolicy 2>/dev/null | grep -q 'warningBytes=-1' && break
            done
            sleep 30   # the launcher and the keyboard come back after it
            if "$ADB" -s "$serial" shell dumpsys netpolicy | grep -q 'warningBytes=[0-9]'; then
                echo "$unit: attempt $attempt, Android's data warning stayed on; restarting it again"
                continue
            fi
        fi
        "$ADB" -s "$serial" logcat -c
        # Recent apps survive a restart. Seven old Files tasks there made download_outlives_screen's
        # swipe hit the wrong card, and the app "never ended" (2026-11-27), so remove every task
        # but home. Android 10 lists TaskRecord{...} with its own ids and is left alone.
        "$ADB" -s "$serial" shell dumpsys activity recents | tr -d '\r' | grep "Recent #" | grep -v "type=home" |
            sed -nE 's/.* Task\{[0-9a-f]+ #([0-9]+) .*/\1/p' | while read -r task; do
            "$ADB" -s "$serial" shell am stack remove "$task" </dev/null >/dev/null 2>&1
        done
        # Downloads emptied: the drives' downloads and pushed files stay across restarts, and
        # 174 of them on Android 10 put file_inputs' SiteSparks.zip below the picker's screen
        # (Stable 0.3.14). Through the media index first, as a plain rm leaves its rows, then the
        # files, then the download manager's own list. Only test files are ever there.
        "$ADB" -s "$serial" shell "content delete --uri content://media/external/file --where \"_data LIKE '/storage/emulated/0/Download/%'\"; rm -rf /sdcard/Download/*; pm clear com.android.providers.downloads" >/dev/null 2>&1
        # The app needs GLES 3. An emulator booted the moment the Mac came up after a macOS
        # update offered only GLES 2 (ro.opengles.version 131072), and the app aborted on every
        # start: 54 failures on emu-29 (2026-12-04). This catches it with the app uninstalled too.
        gles=$("$ADB" -s "$serial" shell getprop ro.opengles.version | tr -d '\r')
        if [ "${gles:-0}" -lt 196608 ]; then
            echo "$unit: attempt $attempt, it offers only GLES ${gles:-unknown}, not 3; restarting it again"
            continue
        fi
        # A release's launch check leaves the app uninstalled; with no app to start, its GPU
        # goes unchecked, and restarting the emulator again can't change that.
        if [ -z "$("$ADB" -s "$serial" shell pm list packages "$PACKAGE" | tr -d '\r')" ]; then
            ok=nogpu; break
        fi
        "$ADB" -s "$serial" shell am start -n "$PACKAGE/.BrowserActivity" -d about:blank >/dev/null
        sleep 20
        pid=$("$ADB" -s "$serial" shell pidof "$PACKAGE" | tr -d '\r')
        dead=$("$ADB" -s "$serial" logcat -d | grep -c "GPU process isn't usable")
        "$ADB" -s "$serial" shell am force-stop "$PACKAGE"
        if [ -n "$pid" ] && [ "$dead" = 0 ]; then ok=1; break; fi
        echo "$unit: attempt $attempt, the app didn't start (GPU process died $dead times); restarting it again"
    done
    if [ "$ok" = nogpu ]; then echo "$unit: up, booted; the app isn't installed, so its GPU went unchecked"
    elif [ -n "$ok" ]; then echo "$unit: up, the app starts"; else echo "$unit: NOT USABLE"; status=1; fi
done
exit $status
