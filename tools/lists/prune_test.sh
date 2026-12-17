#!/bin/bash
# Checks tools/lists/prune.sh and the Lists workflow's use of it, with a gh of its own: a list's
# file stays through the run that replaces it and goes in the run after, a failed run's file goes
# at once, and nothing goes when the names to keep have no manifest.json. For tools/test.sh.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
t=$(mktemp -d)
trap 'rm -rf "${t:?}"' EXIT
mkdir "$t/bin"
cat > "$t/bin/gh" <<'GH'
#!/bin/bash
case "$1 $2" in
  "release view") echo 1 ;;
  "api --paginate") cat "$FAKE/assets.txt" ;;
  "release delete-asset") grep -vxF "$4" "$FAKE/assets.txt" > "$FAKE/next.txt" || true; mv "$FAKE/next.txt" "$FAKE/assets.txt" ;;
  *) echo "gh $*: not expected" >&2; exit 1 ;;
esac
GH
chmod +x "$t/bin/gh"
export PATH="$t/bin:$PATH" FAKE=$t TAG=lists GITHUB_REPOSITORY=o/r
fail() { echo "FAIL prune.sh: $1: the release has $(tr '\n' ' ' < "$t/assets.txt")"; exit 1; }
has() { grep -qxF "$1" "$t/assets.txt"; }

# The workflow hands prune.sh the new manifest's names and those of the manifest in the release.
grep -q 'tools/lists/prune.sh "$RUNNER_TEMP/keep.txt" "$live/names.txt"' "$here/../../.github/workflows/lists.yml" ||
  { echo "FAIL prune.sh: the Lists workflow doesn't keep the files of the manifest in the release"; exit 1; }
[ "$(grep -c 'prune.sh "' "$here/../../.github/workflows/lists.yml")" = 1 ] ||
  { echo "FAIL prune.sh: the Lists workflow deletes in more than one step"; exit 1; }

# The lists go up first, and every form of the manifest last: one up early names missing files.
grep -q "find \"\$out\" -type f ! -name 'manifest\.\*'" "$here/../../.github/workflows/lists.yml" &&
  grep -q '^          upload "$out/manifest.json.sig" "$out/manifest.json" "$out/manifest.signed"$' "$here/../../.github/workflows/lists.yml" ||
  { echo "FAIL prune.sh: the Lists workflow doesn't upload the manifest's three files last"; exit 1; }

# Run 2: the release has run 1's list and a failed run's file; the new manifest names a2.
printf '%s\n' manifest.json manifest.json.sig a-1.txt.zst a-failed.txt.zst > "$t/assets.txt"
printf '%s\n' manifest.json manifest.json.sig a-2.txt.zst > "$t/keep.txt"
printf '%s\n' a-1.txt.zst > "$t/live.txt"
"$here/prune.sh" "$t/keep.txt" "$t/live.txt" > /dev/null
has a-1.txt.zst || fail "the list of the manifest in the release went in the run that replaces it"
has a-failed.txt.zst && fail "a failed run's file stayed"
has manifest.json || fail "the manifest went"
echo a-2.txt.zst >> "$t/assets.txt"

# Run 3: the manifest in the release names a2, the new one a3.
printf '%s\n' manifest.json manifest.json.sig a-3.txt.zst > "$t/keep.txt"
printf '%s\n' a-2.txt.zst > "$t/live.txt"
"$here/prune.sh" "$t/keep.txt" "$t/live.txt" > /dev/null
has a-1.txt.zst && fail "a list two manifests old stayed"
has a-2.txt.zst || fail "the list of the manifest in the release went in the run that replaces it"

# Names with no manifest.json delete nothing.
cp "$t/assets.txt" "$t/before.txt"
if "$here/prune.sh" "$t/live.txt" > /dev/null 2>&1; then fail "names with no manifest.json were taken"; fi
cmp -s "$t/assets.txt" "$t/before.txt" || fail "names with no manifest.json deleted a file"
echo "ok   prune.sh keeps a list one run after its manifest, and deletes a failed run's files"
