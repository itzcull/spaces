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
