#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
unset SPACES_REGISTRY SPACES_LIB SPACES_RESOLVER
bin="$tmp/spaces"
(cd cli && go build -o "$bin" .)
mkdir -p "$tmp/untracked/decisions"
cd "$tmp/untracked"
echo original > decisions/001-existing.md
echo '{"version":1,"name":"untracked","layout":{"decisions":"choices"}}' > space.json
if "$bin" decision create Reuse --json > result; then exit 1; fi
jq -e '.errorCode=="migration_history"' result
[[ ! -e choices ]]
"$bin" init "$tmp/legacy"
cd "$tmp/legacy"
jq '.conventions.decisions.filename="rack-{number}-{slug}.md"' .spaces/snapshot.json > next && mv next .spaces/snapshot.json
touch decisions/rack-042-coat-007.md
if "$bin" decision create Reuse; then exit 1; fi
jq '.conventions.decisions.filename="rack-{slug}-{number}.md"' space.json > next && mv next space.json
if "$bin" decision create Reinterpret; then exit 1; fi
rm decisions/rack-042-coat-007.md
"$bin" init "$tmp/header"
cd "$tmp/header"
"$bin" decision create "Sew trim 007"
jq '.conventions.decisions.filename="{slug}-{number}.md"' space.json > next && mv next space.json
"$bin" decision show 001 --json | jq -e '.data.id=="001"'
jq '.layout.meetings="minutes"' space.json > next && mv next space.json
cp .spaces/snapshot.json original
if "$bin" migration generate "Forget old naming"; then exit 1; fi
cmp original .spaces/snapshot.json
cd "$tmp/legacy"
touch decisions/rack-042-coat-007.md
jq '.layout.decisions="moved"' space.json > next && mv next space.json
if "$bin" config validate; then exit 1; fi
if "$bin" migration generate "Change both"; then exit 1; fi
[[ ! -e .spaces/migrations ]]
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
perl -pi -e 's/^Supersedes: $/Supersedes: 003/' decisions/001-use-go.md
perl -pi -e 's/^Status: Proposed/Status: Superseded/; s/^Superseded by: $/Superseded by: 001/' decisions/003-keep-go.md
if "$bin" decision create Circular --json > cycle; then exit 1; fi
jq -e '.errorCode=="invalid_decision_link"' cycle
mkdir -p "$tmp/templates/decisions"
echo '{"version":1,"name":"templates","conventions":{"decisions":{"template":"./decisions/900-template.md"}}}' > "$tmp/templates/space.json"
echo '# {number} {title}' > "$tmp/templates/decisions/900-template.md"
"$bin" decision create Example --config "$tmp/templates/space.json" --json | jq -e '.data.id=="001"'
touch decisions/9223372036854775807-max.md
if "$bin" decision show 9223372036854775808; then exit 1; fi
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
"$bin" init "$tmp/ledger"
cd "$tmp/ledger"
jq '.conventions.decisions.filename="motion-{number}-{slug}.md"' space.json > next && mv next space.json
echo original > decisions/motion-014-fund.md
"$bin" decision create Vote --json | jq -e '.data.id=="015"'
printf '\nKeep the vote.\n' >> decisions/motion-015-vote.md
awk '{printf "%s\r\n", $0}' decisions/motion-015-vote.md > windows && mv windows decisions/motion-015-vote.md
"$bin" decision show 15 --json | jq -e '.data.status=="Proposed"'
"$bin" decision create Budget --json | jq -e '.data.id=="016"'
"$bin" decision supersede 015 --with 016
grep -q $'^Keep the vote.\r$' decisions/motion-015-vote.md
"$bin" check
mv decisions/motion-016-budget.md decisions/motion-017-budget.md
if "$bin" decision create Confused --json > result; then exit 1; fi
jq -e '.errorCode=="invalid_decision"' result
mv decisions/motion-017-budget.md decisions/motion-016-budget.md
awk '/^Supersedes:/ {$0="Supersedes: 014"} {print}' decisions/motion-016-budget.md > next && mv next decisions/motion-016-budget.md
if "$bin" check --json > result; then exit 1; fi
jq -e '.errorCode=="invalid_decision_link"' result
if "$bin" decision create Broken; then exit 1; fi
if "$bin" doctor --json > result; then exit 1; fi
jq -e '.errorCode=="invalid_decision_link" and any(.items[]; .action|contains("decision"))' result
# A file-size limit interrupts the second replacement after the first is visible.
"$bin" init "$tmp/recovery"
cd "$tmp/recovery"
"$bin" decision create Old
"$bin" decision create Replacement
python3 -c 'print("Rationale " * 20000)' >> decisions/002-replacement.md
cp decisions/002-replacement.md backup
if (ulimit -c 0; ulimit -f 32; "$bin" decision supersede 001 --with 002) 2>/dev/null; then exit 1; fi
grep -q 'Superseded by: 002' decisions/001-old.md
cmp backup decisions/002-replacement.md
if "$bin" doctor --json > result; then exit 1; fi
jq -e '.errorCode=="invalid_decision_link" and (.error|contains("supersede 001 --with 002"))' result
if "$bin" decision create Third; then exit 1; fi
echo "Later edit" >> decisions/002-replacement.md
if "$bin" decision supersede 001 --with 002; then exit 1; fi
grep -q 'Later edit' decisions/002-replacement.md
cp backup decisions/002-replacement.md
cp decisions/001-old.md linked
perl -pi -e 's/^Status: Superseded/Status: Accepted/' decisions/001-old.md
if "$bin" decision supersede 001 --with 002; then exit 1; fi
grep -q 'Status: Accepted' decisions/001-old.md
cp linked decisions/001-old.md
"$bin" decision supersede 001 --with 002
"$bin" decision show 002 --json | jq -e '.data.supersedes=="001" and (.data.text|contains("Rationale"))'
"$bin" check
"$bin" init "$tmp/notes"
cd "$tmp/notes"
echo minutes > decisions/2026-04-notes.md
if "$bin" decision create Ambiguous --json > result; then exit 1; fi
jq -e '.errorCode=="invalid_decision" and (.error|contains("2026-04-notes.md"))' result
