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
for args in '--bad-flag --json' '--json --bad-flag'; do
  # shellcheck disable=SC2086
  if "$bin" check $args > result; then exit 1; else [[ $? == 2 ]]; fi
  jq -se 'length==1 and .[0].code==2 and (.[0].error | contains("bad-flag"))' result
done
mkdir "$tmp/host"
export SPACES_REGISTRY="$tmp/hosts"
printf '{"remote":{"root":"%s","declaration":{"version":1,"name":"remote","layout":{"meetings":"notes"}}}}' "$tmp/host" > "$SPACES_REGISTRY"
"$bin" sync --space remote --directories-only
[[ -d "$tmp/host/notes" && ! -d "$tmp/host/.agents" ]]
"$bin" config show --space remote --json | jq -e '.data.layout.meetings=="notes"'
if "$bin" skill add ./absent --space remote 2> err; then exit 1; fi
grep 'remote.declaration.skills' err
# Never substitute a registered declaration or the current directory for a missing selector.
(
  cd "$tmp/host"
  for selector in '--config=missing.json' '--config=' '--space='; do
    if "$bin" decision create Unintended "$selector" --json > result; then exit 1; fi
    jq -e '.code==2 and .error!=null' result
    [[ ! -e decisions/001-unintended.md ]]
  done
)
echo '{}' > "$tmp/host/space.json"
if "$bin" sync remote; then exit 1; fi
# A relative config parent can also be the name of a different registered space.
cd "$tmp"
"$bin" init ./registered
"$bin" init ./relay
printf '{"relay":{"root":"%s"}}' "$tmp/registered" > "$SPACES_REGISTRY"
"$bin" decision create Local --config ./relay/space.json --json >result
[[ -f relay/decisions/001-local.md && ! -e registered/decisions/001-local.md ]]
"$bin" config show --config "$tmp/relay/space.json" --json >absolute
jq -s -e '.[0].root==.[1].root and .[0].source==.[1].source' result absolute
"$bin" config show --space relay --json | jq -e '.data.name=="registered"'
rejectSelector() {
  if "$bin" decision create Ambiguous "$@" --json > result; then exit 1; else [[ $? == 2 ]]; fi
  jq -e '.errorCode=="invalid_selector" and .root==null' result
}
rejectSelector --config ./relay/space.json --config=./registered/space.json
rejectSelector --config= --config ./relay/space.json
rejectSelector --space relay --space relay
for flag in --json=1 --json=TRUE; do
  if "$bin" check --space relay --space relay "$flag" > result; then exit 1; fi
  jq -e '.errorCode=="invalid_selector"' result
done
rejectSelector --space= --space relay
if "$bin" --json=true check --space=relay --space --json=false > result; then exit 1; fi
jq -e '.errorCode=="invalid_selector"' result
mkdir -p "$tmp/unsaved/meetings"
echo 'keep' > "$tmp/unsaved/meetings/note"
echo '{"version":1,"name":"unsaved","layout":{"meetings":"minutes"}}' > "$tmp/unsaved/space.json"
if "$bin" sync "$tmp/unsaved" --json > result; then exit 1; fi
jq -e '.errorCode=="migration_history"' result
[[ ! -e "$tmp/unsaved/minutes" ]]
[[ ! -e relay/decisions/002-ambiguous.md && ! -e registered/decisions/001-ambiguous.md ]]
"$bin" decision create --config ./relay/space.json --json -- '--config' | jq -e '.data.title=="--config"'
