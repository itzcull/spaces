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
  expect 2 migrate "$root"
  chmod 700 "$root/locked"
  [[ -f $root/new/notes/a && -f $root/file ]]
  expect 2 sync "$root"
  expect 0 rollback "$root"
  [[ -f $root/old/a && -f $root/file && ! -e $root/new/notes ]]
fi
