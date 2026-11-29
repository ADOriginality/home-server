#!/usr/bin/env bash
# Prints the "What changed" part of a release: every commit since the last
# published build-N tag, using each commit's subject and description
# (attribution lines are left out). Usage: scripts/release-notes.sh [rev]
set -euo pipefail
head=${1:-HEAD}
prev=$(git tag --list 'build-*' --merged "$head" --sort=-v:refname | head -n 1 || true)
if [ -n "$prev" ]; then
  range="$prev..$head"
  echo "## What changed since $prev"
else
  range="$head"
  echo "## What changed"
fi
echo
count=0
while read -r sha; do
  [ -z "$sha" ] && continue
  count=$((count + 1))
  echo "### $(git log -1 --format=%s "$sha" | sed "s/ *\[skip ci\]//")"
  body=$(git log -1 --format=%b "$sha" | grep -v -E '^(Co-Authored-By|Claude-Session|Signed-off-by):' || true)
  # Trim leading and trailing blank lines.
  body=$(printf '%s\n' "$body" | sed -e '/./,$!d' | sed -e ':a' -e '/^\n*$/{$d;N;ba' -e '}')
  if [ -n "$body" ]; then
    echo
    printf '%s\n' "$body"
  fi
  echo
done < <(git log --no-merges --reverse --format=%H "$range" | tail -n 40)
if [ "$count" -eq 0 ]; then
  echo "No changes since the last release (rebuilt only)."
  echo
fi
