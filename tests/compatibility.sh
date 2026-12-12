#!/usr/bin/env bash
set -euo pipefail
bin=${1:?Pass the candidate executable}
previous=${2:?Pass the previous executable}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
unset SPACES_REGISTRY SPACES_RESOLVER SPACES_LIB
for fixture in product services research; do
  root="$tmp/$fixture"
  layout=domain
  if [[ $fixture == services ]]; then layout=knowledge; fi
  mkdir -p "$root/.agents/skills/local" "$root/repos/project/.git"
  printf '{"templates":["base","%s","maintenance"]}\n' "$layout" > "$root/space.json"
  echo private > "$root/.agents/skills/local/SKILL.md"
  echo work > "$root/repos/project/dirty"
  echo instructions > "$root/AGENTS.md"
  "$previous" sync "$root"
  cp -R "$root" "$tmp/expected-$fixture"
  "$bin" plan "$root"
  "$bin" check "$root"
  "$bin" sync "$root"
  [[ -z $("$bin" sync "$root") ]]
  diff -r "$tmp/expected-$fixture" "$root"
done
