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
"$bin" adopt
if "$bin" decision create 'A/B' 2>problem; then exit 1; fi
grep 'slash' problem
"$bin" decision create 'Use Go' --json | jq -e '.data.id=="001" and .data.path=="decisions/001-use-go.md"'
grep 'Status: Proposed' decisions/001-use-go.md
printf '\nKeep this reason.\n' >> decisions/001-use-go.md
"$bin" decision create 'Try Rust'
"$bin" decision create 'Keep Go'
"$bin" decision supersede 001 --with 003
"$bin" decision supersede 001 --with 003
"$bin" decision show 1 | grep 'Keep this reason'
"$bin" decision show 003 --json | jq -e '.data.supersedes=="001"'
if "$bin" decision supersede 003 --with 001; then exit 1; fi
mkdir "$tmp/other"
cd "$tmp/other"
printf '# {number} {title}\n## Custom\n' > template.md
echo '{"version":1,"name":"other","layout":{"decisions":"context/choices"},"conventions":{"decisions":{"filename":"d-{number}.md","template":"./template.md"}}}' > space.json
"$bin" decision create First
grep Custom context/choices/d-001.md
"$bin" decision create Next
"$bin" decision supersede 001 --with 002
"$bin" decision list --json | jq -e '.items[0].status=="Superseded"'
"$bin" decision create Concurrent > "$tmp/one" 2>&1 &
first=$!
"$bin" decision create Concurrent > "$tmp/two" 2>&1 &
second=$!
for pid in "$first" "$second"; do
  wait "$pid" || [[ $? == 2 ]]
done
"$bin" decision list --json | jq -e '(.items|length)>=3 and (.items|length)<=4'
grep First context/choices/d-001.md
cp context/choices/d-001.md context/choices/copy.md
if "$bin" decision create Another; then exit 1; fi
