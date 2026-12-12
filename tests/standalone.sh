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
echo '{"version":1,"name":"study","layout":{"decisions":"context/decisions","reports":"reports"}}' > space.json
"$bin" config show --json | jq -e '.data.layout.decisions=="context/decisions" and .data.layout.repos=="repos"'
"$bin" config validate --config "$PWD/space.json"
"$bin" --json config --help | jq -e '.data|contains("show")'
if "$bin" check --json >result; then exit 1; else [[ $? == 1 ]]; fi
jq -e '.code==1 and ([.items[]|select(.status=="missing")]|length)==3' result
for invalid in '{"version":2}' '{"version":1,"name":"a","name":"b"}' '{"version":1,"name":"study","layout":{"x":"DECISIONS"}}' '{"version":1,"name":"study","layout":{"repos":"../out"}}' '{"version":1,"name":"study","conventions":{"decisions":{"filename":"{foo}"}}}' '{"unknown":1}' '{"directories":null}'; do
  echo "$invalid" > space.json
  if "$bin" config validate --json >result; then exit 1; fi
  jq -e '.code==2 and .error!=null' result
done
mkdir "$tmp/host"
export SPACES_REGISTRY="$tmp/hosts"
printf '{"remote":{"root":"%s","declaration":{"version":1,"name":"remote","layout":{"meetings":"notes"}}}}' "$tmp/host" > "$SPACES_REGISTRY"
"$bin" sync --space remote --directories-only
[[ -d "$tmp/host/notes" && ! -d "$tmp/host/.agents" ]]
"$bin" config show --space remote --json | jq -e '.data.layout.meetings=="notes"'
echo '{}' > "$tmp/host/space.json"
if "$bin" sync remote; then exit 1; fi
