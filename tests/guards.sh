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
echo '{"version":1,"name":"study","root":"r","types":{"r":{"kind":"folder"}},"Name":"other"}' > spaces.json
refuse config validate
echo '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"../external":"x"}},"x":{"kind":"folder","accepts":[]}}}' > spaces.json
refuse init "$tmp/unsafe" --config spaces.json
[[ ! -e "$tmp/unsafe" ]]
echo '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"reports":"reports"}},"reports":{"kind":"folder","accepts":[]}}}' > "$tmp/config"
rm spaces.json
touch reports
refuse adopt . --config "$tmp/config"
[[ ! -e spaces.json && ! -e .spaces ]]
rm reports
refuse list --config "$tmp/missing"
"$bin" adopt . --config "$tmp/config"
"$bin" sync
echo private > reports/one
jq '.types.root.requires={choices:"reports"}' spaces.json > next && mv next spaces.json
"$bin" migration generate 'Moved' --move reports=choices
file=.spaces/migrations/001-moved.json
cp "$file" "$tmp/original"
jq '.after.reports="wrong" | .operations[0].to="wrong"' "$file" > next && mv next "$file"
refuse migration apply
[[ -e reports/one && ! -e wrong ]]
cp "$tmp/original" "$file"
mkdir "$tmp/fresh"
cp -R .spaces spaces.json "$tmp/fresh"
"$bin" sync --fresh "$tmp/fresh"
[[ -d "$tmp/fresh/choices" && ! -e "$tmp/fresh/reports" ]]
refuse rollback "$tmp/fresh"
"$bin" migration apply
jq '.name="MOVED"' "$file" > next && mv next "$file"
refuse rollback
[[ -f choices/one ]]
refuse sync --recursive --directories-only
