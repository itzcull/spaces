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
refuse() { if "$bin" "$@"; then echo "unexpected success: $*" >&2; exit 1; fi; }
echo '{"version":1,"name":"study","Name":"other"}' > space.json
refuse config validate
echo '{"version":1,"name":"study","conventions":{"decisions":{"template":"../external"}}}' > space.json
refuse init "$tmp/unsafe" --config space.json
[[ ! -e "$tmp/unsafe" ]]
echo '{"version":1,"name":"study","layout":{"reports":"reports"}}' > "$tmp/config"
echo '{"migrations":[[{"from":"old","to":"next","definition":""}]]}' > space.json
refuse config validate
echo '{"version":1,"name":"study","skills":{"one":{"source":"./skills/same"},"two":{"source":"./skills/same"}}}' > space.json
refuse config show
rm space.json
touch reports
refuse adopt . --config "$tmp/config"
[[ ! -e space.json && ! -e .spaces ]]
rm reports
refuse list --config "$tmp/missing"
echo '{"version":1,"name":"study","conventions":{"decisions":{"template":"./missing.md"}}}' > space.json
refuse sync
[[ ! -e meetings ]]
rm space.json
"$bin" adopt
"$bin" sync
echo private > decisions/one
jq '.layout.decisions="choices"' space.json > next && mv next space.json
"$bin" migration generate 'Moved'
file=.spaces/migrations/001-moved.json
cp "$file" "$tmp/original"
jq '.after.decisions="wrong" | .operations[0].to="wrong"' "$file" > next && mv next "$file"
refuse migration apply
[[ -e decisions/one && ! -e wrong ]]
cp "$tmp/original" "$file"
mkdir "$tmp/fresh"
cp -R .spaces space.json "$tmp/fresh"
"$bin" sync --fresh "$tmp/fresh"
[[ -d "$tmp/fresh/choices" && ! -e "$tmp/fresh/decisions" ]]
refuse rollback "$tmp/fresh"
"$bin" migration apply
jq '.name="MOVED"' "$file" > next && mv next "$file"
refuse rollback
[[ -f choices/one ]]
mkdir "$tmp/invalid"
cd "$tmp/invalid"
echo '{"version":1,"name":"invalid","skills":{"review":{"source":"./absent"}}}' > space.json
refuse config validate
refuse init "$tmp/invalid-init" --config space.json
[[ ! -e "$tmp/invalid-init" ]]
echo '{"version":1,"name":"invalid","layout":{"meetings":"meetings"}}' > space.json
refuse sync --recursive --directories-only
mkdir -p "$tmp/another/decisions"
echo user > "$tmp/another/decisions/001-existing.md"
cd "$tmp/another"
"$bin" adopt
"$bin" decision create Another
[[ -f decisions/002-another.md ]]
grep user decisions/001-existing.md
