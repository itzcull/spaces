#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
unset SPACES_REGISTRY
root="$tmp/lab"
child="$root/projects/apollo"
nested="$child/rig"
mkdir -p "$nested" "$child/.git" "$root/cache/sub" "$root/ignored" "$tmp/outside"
ln -s "$tmp/outside" "$root/link"
echo invalid > "$root/cache/sub/spaces.json"
echo invalid > "$root/ignored/spaces.json"
echo invalid > "$tmp/outside/spaces.json"
echo '{"version":1,"name":"lab","folders":{"parent":{"path":"parent","accepts":[]},"ignored":{"path":"ignored/test","accepts":[]}},"exclude":["cache","ignored"]}' > "$root/spaces.json"
echo '{"version":1,"name":"mission","folders":{"notes":{"path":"cache","accepts":[]}}}' > "$child/spaces.json"
echo invalid > "$nested/spaces.json"
expect 2 sync "$root" --recursive --json
jq -e '.phase=="discovery" and .errorCode=="child_conflict" and (.root|endswith("/apollo/rig"))' "$tmp/out"
[[ ! -e $root/parent ]]
expect 0 sync "$root"
expect 0 check "$root"
[[ -d $root/parent && ! -e $child/cache && ! -e $root/ignored/test ]]
echo '{"version":1,"name":"rig","folders":{"parts":{"path":"parts","accepts":[]}}}' > "$nested/spaces.json"
expect 0 list "$root" --recursive --json
jq -e '[.items[].name]==["lab","mission","rig"] and .items[2].parent==.items[1].path' "$tmp/out"
expect 1 check "$root" --recursive --json
jq -e '[.items[].outcome]==["success","drift","drift"]' "$tmp/out"
expect 0 plan "$root" --recursive
[[ ! -e $child/cache && ! -e $nested/parts ]]
echo local > "$nested/parts"
expect 2 sync "$root" --recursive --json
jq -e '.phase=="preflight" and (.root|endswith("/apollo/rig")) and .errorCode=="resource_conflict" and .details.path=="parts"' "$tmp/out"
[[ ! -e $child/cache && $(<"$nested/parts") == local ]]
rm "$nested/parts"
expect 0 sync "$root" --recursive
[[ -d $child/cache && -d $nested/parts && ! -e $child/parent && ! -e $nested/cache ]]
expect 0 check "$root" --recursive
expect 0 doctor "$root"

# A declared path does not grant access to another space.
echo '{"version":1,"name":"lab","folders":{"a":{"path":"first","accepts":[]},"b":{"path":"projects/apollo/private","accepts":[]}},"exclude":["cache","ignored"]}' > "$root/spaces.json"
expect 2 config validate "$root"
expect 2 sync "$root"
[[ ! -e $root/first && ! -e $child/private ]]
export SPACES_REGISTRY="$tmp/registry"
jq -n --arg root "$root/projects" '{host:{root:$root,declaration:{version:1,name:"host",folders:{}}}}' > "$SPACES_REGISTRY"
expect 2 sync "$root"
expect 0 list "$root" --recursive --json
jq -e '[.items[].name]==["lab"]' "$tmp/out"
