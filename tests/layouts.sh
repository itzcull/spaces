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
"$bin" init "$tmp/new"
[[ -d "$tmp/new/spaces" && -f "$tmp/new/.spaces/snapshot.json" ]]
mkdir -p knowledge/meetings knowledge/decisions
echo keep > knowledge/meetings/a
"$bin" adopt
jq -e '.layout.meetings=="knowledge/meetings"' space.json
[[ ! -d scratch ]]
"$bin" sync
"$bin" check
jq '.layout.meetings="notes"' space.json > tmp && mv tmp space.json
"$bin" config diff --json | jq -e '.items[0].kind=="relocate"'
if "$bin" sync; then exit 1; fi
[[ ! -d notes && -s knowledge/meetings/a ]]
mkdir -p "$tmp/ambiguous"/{meetings,knowledge/meetings}
if "$bin" adopt "$tmp/ambiguous"; then exit 1; fi
[[ ! -f "$tmp/ambiguous/space.json" ]]
