#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
root="$tmp/docs"
mkdir -p "$root/old"
echo keep > "$root/old/a"
echo '{}' >"$SPACES_REGISTRY"
echo '{"templates":[],"migrations":[[{"from":"old","to":"new/notes"}]]}' > "$root/space.json"
expect 0 plan "$root"
grep -q 'move v1 old -> new/notes' "$tmp/out"
expect 1 check "$root"
expect 2 sync "$root"
[[ -f $root/old/a && ! -e $root/new && ! -e $XDG_STATE_HOME ]]
cp "$root/space.json" "$tmp/valid"
echo '{"templates":[],"migrations":[[{"from":"old","to":"old/new"}]]}' > "$root/space.json"
expect 2 plan "$root"
echo '{"templates":[],"migrations":[[{"from":"old","to":"new"},{"from":"old/a","to":"x"}]]}' > "$root/space.json"
expect 2 plan "$root"
cp "$tmp/valid" "$root/space.json"
ln -s "$tmp" "$root/old/link"
expect 2 plan "$root"
unlink "$root/old/link"
mkdir -p "$root/new/notes"
expect 2 plan "$root"
rmdir "$root/new/notes" "$root/new"
expect 0 migrate "$root"
[[ ! -e $root/old && $(<"$root/new/notes/a") == keep ]]
expect 0 migrate "$root"
[[ ! -s $tmp/out ]]
expect 0 check "$root"
echo '{}' > "$root/space.json"
expect 2 check "$root"
cp "$tmp/valid" "$root/space.json"
cp -R "$root" "$tmp/clone"
expect 0 check "$tmp/clone"
expect 2 rollback "$tmp/clone"
echo edit > "$root/new/notes/a"
expect 2 rollback "$root"
[[ $(<"$root/new/notes/a") == edit ]]
echo keep > "$root/new/notes/a"
expect 0 rollback "$root"
[[ $(<"$root/old/a") == keep ]]
expect 1 check "$root"
echo next > "$root/file"
echo '{"templates":[],"migrations":[[{"from":"old","to":"new/notes"}],[{"from":"file","to":"final"}]]}' > "$root/space.json"
expect 0 migrate "$root"
expect 0 rollback "$root"
[[ -f $root/file && -f $root/new/notes/a ]]
expect 0 rollback "$root"
[[ -f $root/old/a ]]

# Fail the second rename after the first succeeded.
if [[ $EUID != 0 ]]; then
  mkdir "$root/locked"
  chmod 500 "$root/locked"
  echo '{"templates":[],"migrations":[[{"from":"old","to":"new/notes"},{"from":"file","to":"locked/file"}]]}' > "$root/space.json"
  expect 2 migrate "$root" --json
  jq -e '.outcome=="partial" and .data.completed==["new/notes"] and .recovery=="review_history"' "$tmp/out"
  chmod 700 "$root/locked"
  [[ -f $root/new/notes/a && -f $root/file ]]
  expect 2 sync "$root"
  expect 0 rollback "$root"
  [[ -f $root/old/a && -f $root/file && ! -e $root/new/notes ]]
fi

for action in sync migrate rollback; do
  project="$tmp/history-$action"
  mkdir "$project"
  echo first > "$project/old"
  echo '{"templates":[],"migrations":[[{"from":"old","to":"v1"}]]}' > "$project/space.json"
  expect 0 migrate "$project"

  mv "$project/v1" "$project/old"
  expect 2 check "$project"
  mv "$project/old" "$project/v1"

  cp "$project/space.json" "$tmp/v1"
  echo '{"templates":[],"migrations":[[{"from":"old","to":"v1"}],[{"from":"other","to":"v2"}]]}' > "$project/space.json"
  echo second > "$project/v2"
  if [[ $action != rollback ]]; then
    expect 0 "$action" "$project"
  fi
  expect 2 rollback "$project"
  [[ -f $project/v1 && -f $project/v2 && ! -e $project/old ]]
  if [[ $action != rollback ]]; then
    cp "$tmp/v1" "$project/space.json"
    expect 2 check "$project"
  fi
done

project="$tmp/interrupted"
mkdir "$project"
echo first > "$project/old"
echo '{"templates":[],"migrations":[[{"from":"old","to":"one"}]]}' > "$project/space.json"
export XDG_STATE_HOME="$tmp/partial"
expect 0 migrate "$project"
for journal in "$XDG_STATE_HOME"/spaces/*.json; do
  jq '.history[0].incomplete=true' "$journal" > "$tmp/next" && mv "$tmp/next" "$journal"
done
echo second > "$project/two"
echo '{"templates":[],"migrations":[[{"from":"old","to":"one"}],[{"from":"other","to":"two"}]]}' > "$project/space.json"
expect 2 rollback "$project"
[[ -f $project/one && -f $project/two && ! -e $project/old ]]

for kind in file directory nested; do
  project="$tmp/type-$kind"
  mkdir "$project"
  echo '{"templates":[],"migrations":[[{"from":"old","to":"new"}]]}' > "$project/space.json"
  case $kind in
    file) printf '[]' > "$project/old" ;;
    directory) mkdir "$project/old" ;;
    nested) mkdir -p "$project/old/child" ;;
  esac
  expect 0 migrate "$project"
  case $kind in
    file) unlink "$project/new"; mkdir "$project/new" ;;
    directory) rmdir "$project/new"; printf '[]' > "$project/new" ;;
    nested) rmdir "$project/new/child"; printf '[]' > "$project/new/child" ;;
  esac
  expect 2 rollback "$project"
  [[ -e $project/new && ! -e $project/old ]]
done
