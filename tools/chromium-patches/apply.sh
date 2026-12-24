#!/bin/bash
# Puts our patches (docs/chromium-upgrade.md, "Our patches") into a Chromium tree, each unless
# it is in already. Every build runs it, as a fetch or gclient sync puts Chromium's files back.
#   tools/chromium-patches/apply.sh <chromium/src> [rosetta]
# rosetta adds rosetta/, for container pb, whose x64 build tools run under Rosetta.
set -uo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
SRC=${1:?the chromium/src to patch}
PATCHES=("$HERE"/*.patch)
[ "${2:-}" = rosetta ] && PATCHES+=("$HERE"/rosetta/*.patch)
for P in "${PATCHES[@]}"; do
  if git -C "$SRC" apply --reverse --check "$P" 2>/dev/null; then echo "  in   ${P##*/}"
  elif git -C "$SRC" apply "$P"; then echo "  put  ${P##*/}"
  else echo "RESULT=failed patch ${P##*/} no longer applies: docs/chromium-upgrade.md, \"Our patches\""; exit 1; fi
done
