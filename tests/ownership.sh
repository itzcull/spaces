#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
echo '{}' > "$SPACES_REGISTRY"

root="$tmp/space"
mkdir "$root"
echo '{"templates":[],"files":{"guide":"old"},"migrations":[[{"from":"a","to":"b"}]]}' > "$root/space.json"
echo note > "$root/a"
expect 0 migrate "$root"
expect 0 sync "$root"
mv "$root" "$tmp/previous"
cp -R "$tmp/previous" "$root"
expect 2 rollback "$root"
[[ -f $root/b && ! -e $root/a ]]
echo '{"templates":[],"files":{"guide":"new"},"migrations":[[{"from":"a","to":"b"}]]}' > "$root/space.json"
expect 0 plan "$root"
grep -q '^conflict guide' "$tmp/out"
expect 2 sync "$root"
[[ $(<"$root/guide") == old ]]
mv "$root" "$tmp/replacement"
mv "$tmp/previous" "$root"
expect 0 rollback "$root"

for kind in file directory; do
  repo="$tmp/$kind"
  mkdir -p "$repo/.git" "$repo/repos/project"
  child="$repo/repos/project"
  echo keep > "$child/notes"
  if [[ $kind == file ]]; then
    echo 'gitdir: elsewhere' > "$child/.git"
  else
    mkdir "$child/.git"
  fi
  echo '{"directories":["first"],"files":{"repos/project/guide":"a"}}' > "$repo/space.json"
  expect 2 sync "$repo"
  [[ ! -e $repo/first && ! -e $child/guide ]]
  echo '{"migrations":[[{"from":"repos/project/notes","to":"notes"}]]}' > "$repo/space.json"
  expect 2 migrate "$repo"
  [[ -f $child/notes && ! -e $repo/notes ]]
  echo keep > "$repo/source"
  echo '{"migrations":[[{"from":"source","to":"repos/project/new"}]]}' > "$repo/space.json"
  expect 2 migrate "$repo"
  [[ -f $repo/source && ! -e $child/new ]]
done

mkdir -p "$tmp/undo/nested"
echo keep > "$tmp/undo/nested/old"
echo '{"migrations":[[{"from":"nested/old","to":"new"}]]}' > "$tmp/undo/space.json"
expect 0 migrate "$tmp/undo"
mkdir "$tmp/undo/nested/.git"
expect 2 rollback "$tmp/undo"
[[ -f $tmp/undo/new ]]

(
  umask 002
  export XDG_STATE_HOME="$tmp/shared-state" SPACES_REGISTRY="$tmp/shared-registry.json"
  echo '{}' > "$SPACES_REGISTRY"
  shared="$tmp/team/project"
  expect 0 init "$shared"
  echo note > "$shared/old"
  echo '{"files":{"docs/guide":"text"},"migrations":[[{"from":"old","to":"archive/note"}]]}' > "$shared/space.json"
  expect 0 migrate "$shared"
  expect 0 sync "$shared"
  printf '{"host":{"root":"%s/host","manifest":{"directories":["notes"]}}}' "$tmp" > "$SPACES_REGISTRY"
  expect 0 sync host --directories-only
  python3 - "$tmp" "$XDG_STATE_HOME" <<'PY'
from pathlib import Path
import sys
for name in ('team', 'team/project', 'team/project/repos', 'team/project/docs',
             'team/project/archive', 'host', 'host/notes'):
    path = Path(sys.argv[1]) / name
    assert path.stat().st_mode & 0o777 == 0o775, path
assert (Path(sys.argv[2]) / 'spaces').stat().st_mode & 0o777 == 0o700
PY
)

mkdir "$tmp/modes"
echo '{"files":{"script":"a","guide":"a"}}' > "$tmp/modes/space.json"
expect 0 sync "$tmp/modes"
chmod 755 "$tmp/modes/script"
chmod 644 "$tmp/modes/guide"
echo '{"files":{"script":"b","guide":"b"}}' > "$tmp/modes/space.json"
expect 0 sync "$tmp/modes"
python3 - "$tmp/modes" <<'PY'
from pathlib import Path
import sys
for name, mode in [('script', 0o755), ('guide', 0o644)]:
    path = Path(sys.argv[1]) / name
    assert path.read_text() == 'b' and path.stat().st_mode & 0o777 == mode
PY

(
  export XDG_STATE_HOME="$tmp/invalid-state"
  mkdir "$tmp/invalid"
  echo '{"files":{"guide":"old"}}' > "$tmp/invalid/space.json"
  expect 0 sync "$tmp/invalid"
  records=("$XDG_STATE_HOME"/spaces/*.json)
  printf 'null' > "${records[0]}"
  echo '{"files":{"guide":"new"}}' > "$tmp/invalid/space.json"
  expect 2 sync "$tmp/invalid"
  grep -Fq "invalid state: ${records[0]}" "$tmp/err"
  [[ $(<"$tmp/invalid/guide") == old && $(<"${records[0]}") == null ]]
)

mkdir "$tmp/aliases"
echo '{"directories":["first"],"files":{"Café":"one","CAFE\u0301":"two"}}' > "$tmp/aliases/space.json"
expect 2 sync "$tmp/aliases"
[[ ! -d $tmp/aliases/first && ! -e $tmp/aliases/Café ]]
echo '{"directories":["first","CAFÉ/note"],"files":{"café":"one"}}' > "$tmp/aliases/space.json"
expect 2 sync "$tmp/aliases"
[[ ! -d $tmp/aliases/first ]]
