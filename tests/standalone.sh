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
echo '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"Notes":"notes"}},"notes":{"kind":"folder","accepts":[]}}}' > spaces.json
PATH=/nonexistent "$bin" plan | grep 'mkdir Notes'
"$bin" config validate --config "$PWD/spaces.json"
"$bin" --json config --help | jq -e '.data|contains("show")'
if "$bin" check --json >"$tmp/result"; then exit 1; else [[ $? == 1 ]]; fi
jq -e '.code==1 and .items==[{"path":"Notes","status":"missing"}]' "$tmp/result"
PATH=/nonexistent "$bin" sync
"$bin" check
for args in '--bad-flag --json' '--json --bad-flag'; do
  # shellcheck disable=SC2086
  if "$bin" check $args > result; then exit 1; else [[ $? == 2 ]]; fi
  jq -se 'length==1 and .[0].code==2 and (.[0].error | contains("bad-flag"))' result
done
mkdir "$tmp/host"
export SPACES_REGISTRY="$tmp/hosts"
printf '{"remote":{"root":"%s","declaration":{"version":1,"name":"remote","root":"root","types":{"root":{"kind":"folder","requires":{"notes":"work"}},"work":{"kind":"folder","accepts":[]}}}}}' "$tmp/host" > "$SPACES_REGISTRY"
"$bin" sync --space remote --directories-only
[[ -d "$tmp/host/notes" && ! -d "$tmp/host/.agents" ]]
"$bin" config show --space remote --json | jq -e ' .data.types.root.requires.notes=="work"'
# Never substitute a registered declaration or the current directory for a missing selector.
(
  cd "$tmp/host"
  for selector in '--config=missing.json' '--config=' '--space='; do
    if "$bin" sync "$selector" --json > result; then exit 1; fi
    jq -e '.code==2 and .error!=null' result
  done
)
echo '{}' > "$tmp/host/spaces.json"
if "$bin" sync remote; then exit 1; fi
# A relative config parent can also be the name of a different registered space.
cd "$tmp"
"$bin" init ./registered
"$bin" init ./relay
printf '{"relay":{"root":"%s"}}' "$tmp/registered" > "$SPACES_REGISTRY"
"$bin" config show --config ./relay/spaces.json --json >result
jq -e '.data.name=="relay"' result
"$bin" config show --config "$tmp/relay/spaces.json" --json >absolute
jq -s -e '.[0].root==.[1].root and .[0].source==.[1].source' result absolute
"$bin" config show --space relay --json | jq -e '.data.name=="registered"'
rejectSelector() {
  if "$bin" sync "$@" --json > result; then exit 1; else [[ $? == 2 ]]; fi
  jq -e '.errorCode=="invalid_selector" and .root==null' result
}
rejectSelector --config ./relay/spaces.json --config=./registered/spaces.json
rejectSelector --config= --config ./relay/spaces.json
rejectSelector --space relay --space relay
for flag in --json=1 --json=TRUE; do
  if "$bin" check --space relay --space relay "$flag" > result; then exit 1; fi
  jq -e '.errorCode=="invalid_selector"' result
done
rejectSelector --space= --space relay
if "$bin" --json=true check --space=relay --space --json=false > result; then exit 1; fi
jq -e '.errorCode=="invalid_selector"' result
