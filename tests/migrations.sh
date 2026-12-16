#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
unset SPACES_REGISTRY
echo '{"version":1,"name":"study","folders":{"notes":{"path":"old","accepts":["note"]},"work":{"path":"work","accepts":[]}},"contentTypes":{"note":{"extensions":["md"],"name":"a"}}}' > "$tmp/input"
root="$tmp/docs"
expect 0 init "$root" --config "$tmp/input"
echo keep > "$root/old/a.md"
jq '.folders.notes.path="new/notes"' "$tmp/input" > "$root/spaces.json"
expect 0 config diff "$root" --json
jq -e '.items==[{"key":"notes","kind":"relocate","before":"old","after":"new/notes"}]' "$tmp/out"
expect 2 sync "$root"
expect 0 migration generate Move --config "$root/spaces.json"
expect 0 plan "$root"
grep -q 'move v1 old -> new/notes' "$tmp/out"
expect 1 check "$root"
expect 2 sync "$root"
[[ -f $root/old/a.md && ! -e $root/new && ! -e $XDG_STATE_HOME ]]
ln -s "$tmp" "$root/old/link"
expect 2 plan "$root"
unlink "$root/old/link"
mkdir -p "$root/new/notes"
expect 2 plan "$root"
rmdir "$root/new/notes" "$root/new"
mkdir -p "$root/old/child"
echo invalid > "$root/old/child/spaces.json"
expect 2 migrate "$root"
[[ ! -e $root/new && -s $root/old/child/spaces.json ]]
rm "$root/old/child/spaces.json"
mkdir "$root/old/.spaces"
expect 2 migrate "$root"
rmdir "$root/old/.spaces"
expect 0 migrate "$root"
[[ ! -e $root/old && $(<"$root/new/notes/a.md") == keep ]]
expect 0 migrate "$root"
[[ ! -s $tmp/out ]]
expect 0 check "$root"
cp -R "$root" "$tmp/clone"
expect 0 check "$tmp/clone"
expect 2 rollback "$tmp/clone"
echo invalid > "$root/new/notes/child/spaces.json"
expect 2 rollback "$root"
rm "$root/new/notes/child/spaces.json"
rmdir "$root/new/notes/child"
printf '[]' > "$root/new/notes/child"
expect 2 rollback "$root"
rm "$root/new/notes/child"
mkdir "$root/new/notes/child"
echo edit > "$root/new/notes/a.md"
expect 2 rollback "$root"
[[ $(<"$root/new/notes/a.md") == edit ]]
echo keep > "$root/new/notes/a.md"
expect 0 rollback "$root"
[[ $(<"$root/old/a.md") == keep ]]
expect 1 check "$root"

# Fail the second rename after the first succeeded.
if [[ $EUID != 0 ]]; then
  project="$tmp/partial"
  expect 0 init "$project" --config "$tmp/input"
  echo keep > "$project/old/a.md"
  echo next > "$project/work/b"
  mkdir "$project/locked"
  jq '.folders.notes.path="new/notes" | .folders.work.path="locked/work"' "$tmp/input" > "$project/spaces.json"
  expect 0 migration generate Both --config "$project/spaces.json"
  chmod 500 "$project/locked"
  expect 2 migrate "$project" --json
  jq -e '.outcome=="partial" and .data.completed==["new/notes"] and .recovery=="review_history"' "$tmp/out"
  chmod 700 "$project/locked"
  expect 2 sync "$project"
  expect 0 rollback "$project"
  [[ -f $project/old/a.md && -f $project/work/b && ! -e $project/new/notes ]]
fi

# A later move made elsewhere cannot become a local undo point.
for action in sync migrate rollback; do
  project="$tmp/history-$action"
  expect 0 init "$project" --config "$tmp/input"
  jq '.folders.notes.path="one"' "$tmp/input" > "$project/spaces.json"
  expect 0 migration generate First --config "$project/spaces.json"
  expect 0 migrate "$project"
  mv "$project/one" "$project/old"
  expect 2 check "$project"
  mv "$project/old" "$project/one"
  jq '.folders.notes.path="one" | .folders.work.path="two"' "$tmp/input" > "$project/spaces.json"
  expect 0 migration generate Second --config "$project/spaces.json"
  mv "$project/work" "$project/two"
  if [[ $action != rollback ]]; then
    expect 0 "$action" "$project"
  fi
  expect 2 rollback "$project"
  [[ -d $project/one && -d $project/two && ! -e $project/old ]]
done

export XDG_STATE_HOME="$tmp/partial-state"
expect 0 migrate "$root"
jq '.folders.notes.path="new/notes" | .folders.work.path="two"' "$tmp/input" > "$root/spaces.json"
expect 0 migration generate Second --config "$root/spaces.json"
for journal in "$XDG_STATE_HOME"/spaces/*.json; do
  jq '.history[0].incomplete=true' "$journal" > "$tmp/next" && mv "$tmp/next" "$journal"
done
expect 2 rollback "$root"
[[ -f $root/new/notes/a.md && -d $root/work && ! -e $root/old ]]

# An existing handwritten declaration gets a private baseline on first sync.
project="$tmp/nested"
mkdir "$project"
echo '{"version":1,"name":"nested","folders":{"work":{"path":"work","accepts":[]},"notes":{"path":"work/notes","accepts":["note"]}},"contentTypes":{"note":{"extensions":["md"],"name":"one"}}}' > "$project/spaces.json"
expect 0 sync "$project"
echo keep > "$project/work/notes/one.md"
jq '.folders.notes.path="work/docs"' "$project/spaces.json" > "$tmp/next"
mv "$tmp/next" "$project/spaces.json"
expect 2 sync "$project"
[[ ! -e $project/work/docs && ! -e $project/.spaces ]]
expect 0 migration generate Rename --config "$project/spaces.json"
expect 0 migrate "$project"
expect 0 check "$project"
expect 0 rollback "$project"
[[ $(<"$project/work/notes/one.md") == keep ]]
expect 0 migrate "$project"

# Moving a tree preserves the declared folders below it in one rename.
jq '.folders.work.path="current" | .folders.notes.path="current/docs"' "$project/spaces.json" > "$tmp/next"
mv "$tmp/next" "$project/spaces.json"
expect 0 migration generate Organize --config "$project/spaces.json"
expect 0 migration plan "$project" --json
jq -e '[.items[] | select(.from)] | length==1 and .[0].from=="work"' "$tmp/out"
expect 2 sync "$project"
expect 0 migrate "$project"
expect 0 check "$project"
expect 0 rollback "$project"
[[ $(<"$project/work/docs/one.md") == keep ]]
expect 0 rollback "$project"
[[ $(<"$project/work/notes/one.md") == keep ]]
