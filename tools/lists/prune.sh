#!/bin/bash
# Deletes from the lists release every file that none of the given files of names lists, for
# .github/workflows/lists.yml. One of them must name manifest.json, or it deletes nothing.
# GitHub answers a delete with an error now and then. What is left is tried twice more, and then
# left to the next run with a warning: a file too many is no reason to publish no lists.
#
#   TAG=lists GITHUB_REPOSITORY=debkosh/project-b tools/lists/prune.sh keep.txt [more.txt ...]
set -euo pipefail
t=$(mktemp -d)
cat "$@" > "$t/keep.txt"
grep -qx manifest.json "$t/keep.txt" || { echo "the names to keep have no manifest.json: deleting nothing"; exit 1; }
id=$(gh release view "$TAG" --repo "$GITHUB_REPOSITORY" --json databaseId -q .databaseId)
gh api --paginate "repos/$GITHUB_REPOSITORY/releases/$id/assets?per_page=100" --jq '.[].name' > "$t/assets.txt"
stale=$(grep -vxF -f "$t/keep.txt" "$t/assets.txt" || true)
left=$stale
for pause in 0 15 60; do
  [ -n "$left" ] || break
  sleep "$pause"
  again=
  for n in $left; do
    gh release delete-asset "$TAG" "$n" --repo "$GITHUB_REPOSITORY" -y 2> "$t/error.txt" && continue
    # Gone already, by a delete that GitHub did and still answered with an error.
    grep -qE "^asset .* not found in release|^HTTP 404" "$t/error.txt" && continue
    echo "$n: $(cat "$t/error.txt")"
    again="$again $n"
  done
  left=$again
done
for n in $left; do echo "::warning::$n could not be deleted: the next run tries again"; done
count() { printf '%s\n' $1 | grep -c . || true; }
echo "$(wc -l < "$t/assets.txt") files, $(count "$stale") to delete, $(count "$left") left for the next run"
