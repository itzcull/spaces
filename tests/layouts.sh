#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"

expect 2 init "$tmp/design room"
grep 'design room.*--config' "$tmp/err"
PATH=/nonexistent "$SPACES_CLI" init "$tmp/new"
[[ $(ls -A "$tmp/new") == $'.spaces\nspaces.json' ]]
jq -e '. == {"version":1,"name":"new","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}' "$tmp/new/spaces.json"
mkdir -p "$tmp/new/.agents/skills/local"
echo original > "$tmp/new/.agents/skills/local/SKILL.md"
PATH=/nonexistent "$SPACES_CLI" sync "$tmp/new"
[[ $(<"$tmp/new/.agents/skills/local/SKILL.md") == original ]]

echo '{"version":1,"name":"studio","root":"root","namingRules":{"word":"[a-z]+"},"types":{"root":{"kind":"folder","requires":{"Client Work":"work"}},"work":{"kind":"folder","requires":{"Notes":"notes"}},"notes":{"kind":"folder","accepts":["note"]},"note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/word"}}}}' > "$tmp/input"
expect 0 init "$tmp/design room" --config "$tmp/input"
cmp "$tmp/input" "$tmp/design room/spaces.json"
[[ -d "$tmp/design room/Client Work/Notes" ]]
expect 0 check "$tmp/design room"

root="$tmp/study"
mkdir -p "$root/meetings"
echo keep > "$root/meetings/a"
expect 0 adopt "$root" --dry-run --json
jq -e '.data.types.root.accepts==[] and [.items[].path]==["spaces.json",".spaces/snapshot.json"]' "$tmp/out"
expect 0 adopt "$root" --config "$tmp/input" --dry-run --json
jq -e 'any(.items[]; .resource=="notes" and .origin=="configured")' "$tmp/out"
[[ ! -e $root/spaces.json && ! -e $root/.spaces ]]
expect 0 adopt "$root" --config "$tmp/input"
[[ ! -e "$root/Client Work" && -s "$root/.spaces/snapshot.json" ]]
expect 0 sync "$root"
expect 1 check "$root"
grep -q "meetings: no_matching_type" "$tmp/out"
[[ -d "$root/Client Work/Notes" && $(<"$root/meetings/a") == keep ]]
jq '.types.notes.accepts=[] | .exclude=["tmp"]' "$root/spaces.json" > "$tmp/next"
mv "$tmp/next" "$root/spaces.json"
expect 0 config diff "$root" --json
jq -e '[.items[].key]==["types","exclude"]' "$tmp/out"
