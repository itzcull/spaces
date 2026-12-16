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
echo '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"meetings":"collection"},"accepts":["text","extra"]},"collection":{"kind":"folder","accepts":["text"]},"text":{"kind":"file","extensions":["md"]},"extra":{"kind":"folder","accepts":[]}},"exclude":["private","preview","report","failure"]}' > "$tmp/input"
"$bin" adopt . --config "$tmp/input"
"$bin" sync
echo text > meetings/a.md
printf '%s\n' '[mixed](MEETINGS/Board(East).md)' '[escaped](meetings/Board\(East\).md)' > cases.md
echo text > 'meetings/a file.md'
echo '[notes](meetings/a.md)' > README.md
mapto() {
  jq --arg p "$1" '
    ($p | split("/")) as $parts |
    if ($parts|length)==1 then .types.root.requires={($p):"collection"}
    else .types.root.requires={($parts[0]):"section"} |
      .types.section={kind:"folder",requires:{($parts[1]):"collection"}} end' spaces.json > next
  mv next spaces.json
}
mapto context/meetings
"$bin" migration generate 'Move notes' --move meetings=context/meetings
"$bin" migration generate 'Move notes'
[[ -f .spaces/migrations/001-move-notes.json && ! -e context && ! -f .spaces/migrations/002-move-notes.json ]]
printf '%s\n' '[Angle](<meetings/a file.md>) [Encoded](%6Deetings/a%20file.md#intro)' '[Outside](https://example.org/meetings/a.md)' >> README.md
printf '%s\n' '[minutes][report]' '[report]: <meetings/a file.md> "Report"' '[note]: meetings/a.md#top' \
  "\`[sample](meetings/a.md)\` [actual](meetings/a.md)" '```markdown' '[example](meetings/a.md)' '```' \
  '~~~' '[example]: meetings/a.md' '~~~' > links.md
mkdir private nested
echo invalid > nested/spaces.json
echo '[notes](../meetings/a.md)' > nested/link.md
cp nested/link.md private/link.md
"$bin" migration plan --json > preview
jq -e 'all(.items[]; ((.referrer // "") | endswith("link.md") | not))' preview
jq -e '[.items[]|select(.referrer=="cases.md")|.target] == ["MEETINGS/Board(East).md","meetings/Board(East).md"]' preview
jq -e '[.items[]|select(.referrer=="links.md")|[.line,.target]] ==
  [[2,"meetings/a file.md"],[3,"meetings/a.md"],[4,"meetings/a.md"]]' preview
jq -e '[.items[] | select(.referrer=="README.md")] |
  length==3 and .[0].line==1 and .[1].line==2 and .[2].column>.[1].column and
  .[1].target=="meetings/a file.md" and .[2].target==.[1].target' preview
"$bin" plan > preview
grep 'README.md:2:' preview
if grep -q 'mkdir context/meetings' preview; then exit 1; fi
if "$bin" sync; then exit 1; fi
"$bin" migration apply
[[ -f context/meetings/a.md ]]
"$bin" migration show 1 --json | jq -e '.items[0].status=="applied"'
mapto meetings
if "$bin" migration generate 'Revisit' --move context/meetings=meetings; then exit 1; fi
mapto meetings/archive
if "$bin" migration generate 'Reuse ancestor' --move context/meetings=meetings/archive; then exit 1; fi
mapto context/meetings
jq '.types.root.requires.meetings="extra"' spaces.json > next && mv next spaces.json
if "$bin" sync; then exit 1; fi
[[ ! -e meetings ]]
jq 'del(.types.root.requires.meetings)' spaces.json > next && mv next spaces.json
mapto notes
"$bin" migration generate 'Shorten' --move context/meetings=notes
"$bin" migration apply
"$bin" check
cp -R "$PWD" "$tmp/copy"
"$bin" migration rollback --json | jq -e '.data.version==2 and .data.restored==["context/meetings"]'
[[ -s context/meetings/a.md ]]
"$bin" migration rollback
[[ -s meetings/a.md ]]
"$bin" migration plan
"$bin" migration apply
"$bin" check
if "$bin" migration rollback "$tmp/copy"; then exit 1; fi
"$bin" migration list --json | jq -e '.items[-1].rollback and (.items[0].rollback|not)'
echo edit > notes/a.md
"$bin" migration show 2 --json | jq -e '.items[0] | .rollback==false and (.rollbackReason|contains("changed"))'
"$bin" migration list | grep 'rollback=false.*changed'
if "$bin" doctor --json > report; then exit 1; else [[ $? == 1 ]]; fi
jq -e 'any(.items[]; .severity=="warning" and (.reason|contains("rollback blocked")))' report
"$bin" check
if "$bin" rollback --json > failure; then exit 1; fi
jq -e '.errorCode=="rollback_blocked"' failure
grep edit notes/a.md
"$bin" migration create 'Review'
if "$bin" migration apply; then exit 1; fi
[[ -s notes/a.md ]]
jq '.types.root.requires.spaces="extra"' "$tmp/input" > "$tmp/parent-input"
"$bin" init "$tmp/parent" --config "$tmp/parent-input"
cd "$tmp/parent"
"$bin" init spaces/child
cp .spaces/snapshot.json original
jq 'del(.types.root.requires.spaces) | .types.root.requires.practices="extra"' spaces.json > next && mv next spaces.json
if "$bin" migration generate 'Move children' --move spaces=practices 2>err; then exit 1; fi
grep 'child space' err
cmp original .spaces/snapshot.json
[[ ! -d .spaces/migrations && -f spaces/child/spaces.json ]]
"$bin" init annex
mkdir occupied
echo preserve > occupied/note
for target in "annex/calls" occupied; do
  jq --arg p "$target" '
    .types.root.requires={spaces:"extra"} |
    if $p=="occupied" then .types.root.requires.occupied="collection"
    else .types.root.requires.annex="section" |
      .types.section={kind:"folder",requires:{calls:"collection"}} end' "$tmp/parent-input" > spaces.json
  if "$bin" migration generate Impossible --move "meetings=$target" --json > result; then exit 1; fi
  jq -e --arg path "$target" '.errorCode=="migration_endpoint" and .details.resource=="meetings" and .details.from=="meetings" and .details.to==$path and .recovery=="review_endpoints" and (.error | contains($path))' result
  cmp original .spaces/snapshot.json
  [[ ! -e .spaces/migrations && ! -e annex/calls && -s occupied/note ]]
done
