#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
bin="$tmp/spaces"
go build -o "$bin" .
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
for selector in '--config=missing.json' '--config='; do
  if "$bin" sync "$selector" --json > result; then exit 1; fi
  jq -e '.code==2 and .error!=null' result
done
cd "$tmp"
"$bin" init ./relay
"$bin" config show --config ./relay/spaces.json --json >result
jq -e '.data.name=="relay"' result
"$bin" config show --config "$tmp/relay/spaces.json" --json >absolute
jq -s -e '.[0].root==.[1].root and .[0].source==.[1].source' result absolute
rejectSelector() {
  if "$bin" sync "$@" --json > result; then exit 1; else [[ $? == 2 ]]; fi
  jq -e '.errorCode=="invalid_selector" and .root==null' result
}
rejectSelector --config ./relay/spaces.json --config=./study/spaces.json
rejectSelector --config= --config ./relay/spaces.json
rejectSelector ./study --config ./relay/spaces.json
for flag in --json=1 --json=TRUE; do
  if "$bin" check --config relay/spaces.json --config study/spaces.json "$flag" > result; then exit 1; fi
  jq -e '.errorCode=="invalid_selector"' result
done
if "$bin" --json=true check --config=relay/spaces.json --config --json=false > result; then exit 1; fi
jq -e '.errorCode=="invalid_selector"' result
