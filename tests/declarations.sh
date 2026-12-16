#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
root="$tmp/study"
mkdir "$root"
reject() {
  printf '%s\n' "$1" > "$root/spaces.json"
  expect 2 config validate "$root" --json
  jq -e --arg reason "$2" '.code==2 and (.error|contains($reason))' "$tmp/out" >/dev/null
}

reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"../work":"work"}},"work":{"kind":"folder","accepts":[]}}}' 'unsafe child'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"A":"one","a":"one"}},"one":{"kind":"folder","accepts":[]}}}' 'same path'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"a":"unknown"}}}}' 'unknown type'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]},"note":{"kind":"file","extensions":["txt"],"name":""}}}' 'types.note'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}},"exclude":[".spaces"]}' 'unsafe exclude'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}},"unknown":1}' 'unknown field'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}},"name":"second"}' 'duplicate key'
reject '{"version":1,"name":"study","root":"root","types":null}' 'null'
reject '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}}} {}' 'trailing'

echo '{"version":1,"name":"study","root":"root","namingRules":{"word":"[a-z]+"},"types":{"root":{"kind":"folder","requires":{"Client Work":"work"}},"work":{"kind":"folder","requires":{"Notes":"research"}},"research":{"kind":"folder","accepts":["note"]},"note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/word"},"requires":{"fields":["source"],"sections":["Findings"]},"templates":{"short":{"source":"templates/short.md","filename":"{slug}"}}}},"exclude":["templates"]}' > "$root/spaces.json"
expect 2 config validate "$root"
grep 'types.note.templates.short.*templates/short.md' "$tmp/err"
mkdir "$root/templates"
sourceFile="$root/templates/short.md"
printf '%s\n' '---' 'source: site' '---' '# Findings' > "$tmp/note"
ln -s "$tmp/note" "$sourceFile"
expect 2 config validate "$root"
rm "$sourceFile"
printf '# Findings\n' > "$sourceFile"
expect 2 config validate "$root"
grep 'note.templates.short.*source' "$tmp/err"
printf '%s\n' '---' 'source: a' '---' '~~~' '# Findings' '~~~' > "$sourceFile"
expect 2 config validate "$root"
grep 'note.templates.short.*Findings' "$tmp/err"
cp "$tmp/note" "$sourceFile"
cp "$root/spaces.json" "$tmp/valid"
jq '.types.note.templates.short.filename="{date}-{slug}"' "$tmp/valid" > "$root/spaces.json"
expect 2 config validate "$root"
grep 'note.templates.short.*filename' "$tmp/err"
cp "$tmp/valid" "$root/spaces.json"
expect 0 config validate "$root"
expect 0 config show "$root" --json
jq -e --slurpfile expected "$root/spaces.json" '.data==$expected[0]' "$tmp/out"
expect 0 sync "$root"
[[ $(ls -A "$root") == $'Client Work\nspaces.json\ntemplates' && -d "$root/Client Work/Notes" ]]
expect 0 sync "$root"
[[ ! -s "$tmp/out" ]]
