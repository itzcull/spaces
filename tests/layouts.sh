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
if "$bin" init "$tmp/design room" 2>problem; then exit 1; fi
grep 'design room.*--config' problem
"$bin" init "$tmp/new"
"$bin" meeting filename 2028-02-29 "Road Map" --config "$tmp/new/space.json" --json | jq -e '.data=="2028-02-29-road-map.md"'
jq '.conventions.meetings.filename="{slug}_{date}.md"' "$tmp/new/space.json" > next && mv next "$tmp/new/space.json"
[[ $("$bin" meeting filename 2028-02-29 "Road Map" --config "$tmp/new/space.json") == road-map_2028-02-29.md ]]
if "$bin" meeting filename 2027-02-29 "Road Map" --config "$tmp/new/space.json"; then exit 1; fi
[[ -z $(ls -A "$tmp/new/meetings") ]]
[[ -d "$tmp/new/spaces" && -f "$tmp/new/.spaces/snapshot.json" ]]
mkdir -p spaces
touch spaces/east
echo '{"version":1,"name":"study","spaces":{"east":{}}}' > "$tmp/proposal"
if "$bin" adopt . --config "$tmp/proposal" --dry-run; then exit 1; fi
rm spaces/east
mkdir -p knowledge/meetings knowledge/decisions
echo keep > knowledge/meetings/a
"$bin" adopt --help > help
grep 'adopt .*--config' help
if grep -q -- '--diff' help; then exit 1; fi
"$bin" adopt --dry-run --json > preview
[[ ! -e space.json && ! -e .spaces ]]
jq -e '[.items[]|select(.status=="create").path] == ["space.json",".spaces/snapshot.json"]' preview
jq -e 'any(.items[]; .resource=="meetings" and .origin=="inferred") and any(.items[]; .resource=="repos" and .origin=="default")' preview
"$bin" adopt --dry-run --config "$tmp/new/space.json" . --json | jq -e '.data.layout.meetings=="meetings"'
[[ ! -e space.json && ! -e .spaces ]]
"$bin" adopt --dry-run --template base --json | jq -e '[.items[].path]==["space.json"]'
"$bin" adopt > result
grep '^created space.json' result
grep '^created .spaces/snapshot.json' result
grep 'Adopted .*study' result
grep 'repos -> repos (default)' result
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
