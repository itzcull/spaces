#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
unset SPACES_REGISTRY
root="$tmp/study"
mkdir "$root"
reject() {
  printf '%s\n' "$1" > "$root/spaces.json"
  expect 2 config validate "$root" --json
  jq -e --arg reason "$2" '.code==2 and (.error|contains($reason))' "$tmp/out" >/dev/null
}

reject '{"version":1,"name":"study","folders":{"a":{"path":"../work","accepts":[]}}}' 'unsafe path'
reject '{"version":1,"name":"study","folders":{"a":{"path":"A","accepts":[]},"b":{"path":"A","accepts":[]}}}' 'same path'
reject '{"version":1,"name":"study","folders":{"a":{"path":".","accepts":["note"]}}}' 'unknown content type'
reject '{"version":1,"name":"study","folders":{},"contentTypes":{"note":{"extensions":["txt"],"name":"["}}}' 'contentTypes.note'
reject '{"version":1,"name":"study","folders":{},"exclude":[".spaces"]}' 'unsafe exclude'
reject '{"version":1,"name":"study","folders":{},"unknown":1}' 'unknown field'
reject '{"version":1,"name":"study","folders":{},"name":"second"}' 'duplicate key'
reject '{"version":1,"name":"study","folders":null}' 'null'
reject '{"version":1,"name":"study","folders":{}} {}' 'trailing'

echo '{"version":1,"name":"study","folders":{"research":{"path":"Client Work/Notes","accepts":["note"],"subfolders":true}},"contentTypes":{"note":{"extensions":["md"],"name":"[a-z]+","requires":{"fields":["source"],"sections":["Findings"]},"templates":{"short":{"source":"templates/short.md","filename":"{slug}"}}}},"exclude":["templates"]}' > "$root/spaces.json"
expect 0 config validate "$root"
expect 0 config show "$root" --json
jq -e --slurpfile expected "$root/spaces.json" '.data==$expected[0]' "$tmp/out"
expect 0 sync "$root"
[[ $(ls -A "$root") == $'Client Work\nspaces.json' && -d "$root/Client Work/Notes" ]]
expect 0 sync "$root"
[[ ! -s "$tmp/out" ]]
