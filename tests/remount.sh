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
echo '{"version":1,"name":"study","folders":{"work":{"path":"work","accepts":[]}}}' > "$tmp/input"
"$bin" adopt . --config "$tmp/input"
"$bin" sync
jq '.folders.work.path="new"' spaces.json > next && mv next spaces.json
"$bin" migration generate Move
"$bin" migrate
records=("$XDG_STATE_HOME"/spaces/*.json)
mv "${records[0]}" "$tmp/prior-device.json"
if "$bin" sync 2>"$tmp/err"; then exit 1; fi
grep 'checkout identity' "$tmp/err"
mv "$tmp/prior-device.json" "${records[0]}"
"$bin" check
jq '.birthTime="prior-checkout"' "${records[0]}" > "$tmp/replaced"
mv "$tmp/replaced" "${records[0]}"
if "$bin" check 2>"$tmp/err"; then exit 1; fi
grep 'checkout identity' "$tmp/err"
mkdir "$tmp/replacement"
cp -R . "$tmp/replacement/"
"$bin" check "$tmp/replacement"
