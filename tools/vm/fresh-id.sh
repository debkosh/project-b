#!/bin/bash
# A copy of a DMG whose app has another app id, for the VM: macOS keeps an app's answer about
# notifications by its id for good, so a VM that has answered never asks again, and the copy
# meets the question as a new Mac does (docs/vm-testing.md). Signed ad hoc; nobody gets it.
#   tools/vm/fresh-id.sh <DMG> <app id> <new DMG>
set -euo pipefail
[ $# = 3 ] || { sed -n '2,5p' "$0" | cut -c3-; exit 2; }
WORK=$(mktemp -d)
WORK=$(cd "$WORK" && pwd -P)
# Whatever happens, no image of ours is left mounted.
trap 'for m in "$WORK/from" "$WORK/to"; do if mount | grep -qF " on $m "; then hdiutil detach -quiet -force "$m"; fi; done; rm -rf "${WORK:?}"' EXIT

detach() {
    for attempt in 1 2 3 4 5 6; do
        hdiutil detach "$1" > /dev/null && return
        sleep 5
    done
    return 1
}

mkdir "$WORK/from" "$WORK/to" "$WORK/app"
hdiutil attach -quiet -nobrowse -readonly -mountpoint "$WORK/from" "$1"
ditto "$WORK/from/Project B.app" "$WORK/app/Project B.app"
detach "$WORK/from"
/usr/libexec/PlistBuddy -c "Set :CFBundleIdentifier $2" "$WORK/app/Project B.app/Contents/Info.plist"
codesign --force --sign - "$WORK/app/Project B.app"
codesign --verify --deep "$WORK/app/Project B.app"

# Mounted and unmounted by hand, as tools/package.sh does it and says why.
hdiutil create -quiet -size "$(( $(du -sk "$WORK/app" | cut -f1) / 1024 + 64 ))m" -fs HFS+ -volname "Project B" "$WORK/rw.dmg"
hdiutil attach -quiet -nobrowse -noverify -mountpoint "$WORK/to" "$WORK/rw.dmg"
ditto "$WORK/app" "$WORK/to"
detach "$WORK/to"
hdiutil convert -quiet "$WORK/rw.dmg" -format ULMO -ov -o "$3"
hdiutil verify -quiet "$3"
echo "$3: $2"
