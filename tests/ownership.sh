#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
echo '{}' > "$SPACES_REGISTRY"
echo '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"work":"work"}},"work":{"kind":"folder","accepts":[]}}}' > "$tmp/input"

(
  umask 002
  shared="$tmp/team/project"
  expect 0 init "$shared" --config "$tmp/input"
  echo keep > "$shared/work/guide"
  jq '.types.root.requires={archive:"archive"} | .types.archive={kind:"folder",requires:{notes:"work"}}' "$tmp/input" > "$shared/spaces.json"
  expect 0 migration generate Archive --move work=archive/notes --config "$shared/spaces.json"
  expect 0 migrate "$shared"
  jq -n --arg root "$tmp/host" --slurpfile config "$tmp/input" '{host:{root:$root,declaration:$config[0]}}' > "$SPACES_REGISTRY"
  expect 0 sync host --directories-only
  python3 - "$tmp" "$XDG_STATE_HOME" <<'PY'
from pathlib import Path
import sys
for name in ('team', 'team/project', 'team/project/archive/notes',
             'team/project/archive', 'host', 'host/work'):
    path = Path(sys.argv[1]) / name
    assert path.stat().st_mode & 0o777 == 0o775, path
assert (Path(sys.argv[2]) / 'spaces').stat().st_mode & 0o777 == 0o700
PY
)

root="$tmp/team/project"
mv "$root" "$tmp/previous"
cp -R "$tmp/previous" "$root"
expect 2 rollback "$root"
[[ -f $root/archive/notes/guide && ! -e $root/work ]]
mv "$root" "$tmp/replacement"
mv "$tmp/previous" "$root"
expect 0 rollback "$root"
[[ $(<"$root/work/guide") == keep ]]

records=("$XDG_STATE_HOME"/spaces/*.json)
printf 'null' > "${records[0]}"
expect 2 sync "$root"
grep -Fq "invalid state: ${records[0]}" "$tmp/err"
[[ $(<"$root/work/guide") == keep && $(<"${records[0]}") == null ]]

mkdir "$tmp/aliases"
echo '{"version":1,"name":"aliases","root":"root","types":{"root":{"kind":"folder","requires":{"first":"empty","Café":"empty","CAFE\u0301":"empty"}},"empty":{"kind":"folder","accepts":[]}}}' > "$tmp/aliases/spaces.json"
expect 2 sync "$tmp/aliases"
[[ ! -d $tmp/aliases/first && ! -e $tmp/aliases/Café ]]
