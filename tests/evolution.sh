#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
unset SPACES_REGISTRY SPACES_LIB SPACES_RESOLVER
bin="$tmp/spaces"
(cd cli && go build -o "$bin" .)
mkdir "$tmp/study"
cd "$tmp/study"
"$bin" adopt
"$bin" sync
echo text > meetings/a.md
echo '[notes](meetings/a.md)' > README.md
mapto() { jq --arg p "$1" '.layout.meetings=$p' space.json > next && mv next space.json; }
mapto context/meetings
"$bin" migration generate 'Move notes'
"$bin" migration generate 'Move notes'
[[ -f .spaces/migrations/001-move-notes.json && ! -e context && ! -f .spaces/migrations/002-move-notes.json ]]
"$bin" migration plan | grep 'README.md'
if "$bin" sync; then exit 1; fi
"$bin" migration apply
[[ -f context/meetings/a.md ]]
"$bin" migration show 1 --json | jq -e '.items[0].status=="applied"'
mapto notes
"$bin" migration generate 'Shorten'
"$bin" migration apply
"$bin" check
cp -R "$PWD" "$tmp/copy"
"$bin" migration rollback
[[ -s context/meetings/a.md ]]
"$bin" migration rollback
[[ -s meetings/a.md ]]
"$bin" migration plan
"$bin" migration apply
"$bin" check
if "$bin" migration rollback "$tmp/copy"; then exit 1; fi
"$bin" migration list --json | jq -e '.items[-1].rollback and (.items[0].rollback|not)'
echo edit > notes/a.md
"$bin" migration show 2 --json | jq -e '.items[0] | .rollback==false and (.rollbackReason|contains("changed"))'
"$bin" migration list | grep 'rollback=false.*changed'
if "$bin" doctor --json > report; then exit 1; else [[ $? == 1 ]]; fi
jq -e 'any(.items[]; .severity=="warning" and (.reason|contains("rollback blocked")))' report
"$bin" check
if "$bin" rollback; then exit 1; fi
grep edit notes/a.md
"$bin" migration create 'Review'
if "$bin" migration apply; then exit 1; fi
[[ -s notes/a.md ]]
