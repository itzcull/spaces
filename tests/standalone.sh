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
echo '{"templates":["maintenance","domain","knowledge","base"]}' > space.json
PATH=/nonexistent "$bin" plan | grep 'create policies/space.md'
PATH=/nonexistent "$bin" sync
"$bin" check
[[ -d knowledge/domain && -d domains && -d scratch && -s .agents/skills/space-maintenance/SKILL.md ]]
