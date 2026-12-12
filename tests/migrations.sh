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
