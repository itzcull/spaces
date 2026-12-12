#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
previous=${1:?Pass the previous packaged spaces executable}
echo '{}' > "$SPACES_REGISTRY"

root="$tmp/Café & Notes"
mkdir -p "$root/old"
printf keep > "$root/old/é & <note>"
echo '{"files":{"guide":"first"},"migrations":[[{"from":"old","to":"new"}]]}' > "$root/space.json"
"$previous" migrate "$root"
"$previous" sync "$root"

echo '{"files":{"guide":"second"},"migrations":[[{"from":"old","to":"new"}]]}' > "$root/space.json"
expect 0 sync "$root"
[[ $(<"$root/guide") == second ]]
expect 0 rollback "$root"
[[ $(<"$root/old/é & <note>") == keep ]]

expect 0 migrate "$root"
"$previous" rollback "$root"
[[ $(<"$root/old/é & <note>") == keep ]]
