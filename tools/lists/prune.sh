#!/bin/bash
# Deletes from the lists release every file that none of the given files of names lists, for
# .github/workflows/lists.yml. One of them must name manifest.json, or it deletes nothing.
#
#   TAG=lists GITHUB_REPOSITORY=debkosh/project-b tools/lists/prune.sh keep.txt [more.txt ...]
set -euo pipefail
t=$(mktemp -d)
cat "$@" > "$t/keep.txt"
grep -qx manifest.json "$t/keep.txt" || { echo "the names to keep have no manifest.json: deleting nothing"; exit 1; }
id=$(gh release view "$TAG" --repo "$GITHUB_REPOSITORY" --json databaseId -q .databaseId)
gh api --paginate "repos/$GITHUB_REPOSITORY/releases/$id/assets?per_page=100" --jq '.[].name' > "$t/assets.txt"
stale=$(grep -vxF -f "$t/keep.txt" "$t/assets.txt" || true)
for n in $stale; do
  gh release delete-asset "$TAG" "$n" --repo "$GITHUB_REPOSITORY" -y
done
echo "$(wc -l < "$t/assets.txt") files, $(printf '%s' "$stale" | grep -c . || true) deleted"
