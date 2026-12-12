#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export XDG_STATE_HOME="$tmp/state"
unset SPACES_REGISTRY SPACES_LIB SPACES_RESOLVER
bin="$tmp/spaces"
(cd cli && go build -o "$bin" .)
mkdir "$tmp/study"
cd "$tmp/study"
"$bin" init "$tmp/team"
cd "$tmp/team"
"$bin" skill list --json | jq -e '.items|length==3'
if "$bin" skill add 'https://example.invalid/demo.git?token=TEST_SECRET' --ref HEAD --json > out; then exit 1; fi
! grep -q TEST_SECRET out || exit 1
mkdir -p skills/review/refs
printf 'review' > skills/review/SKILL.md
printf 'notes' > skills/review/refs/a
"$bin" skill add ./skills/review
[[ ! -d .agents/skills/review ]]
"$bin" skill sync
cmp skills/review/refs/a .agents/skills/review/refs/a
echo mine > .agents/skills/review/refs/a
echo updated > skills/review/SKILL.md
if "$bin" sync; then exit 1; fi
grep review .agents/skills/review/SKILL.md
"$bin" skill remove review
"$bin" sync
grep mine .agents/skills/review/refs/a
jq '.conventions.decisions.skill="./skills/review"' space.json > next && mv next space.json
"$bin" sync
grep updated .agents/skills/spaces-decisions/SKILL.md
if "$bin" skill remove spaces-cli 2> err; then exit 1; fi
grep 'built-in' err
if "$bin" skill remove absent 2> err; then exit 1; fi
grep 'skill list' err
ln -s /tmp skills/review/bad
if "$bin" skill sync; then exit 1; fi
unlink skills/review/bad
mkdir "$tmp/remote"
git -C "$tmp/remote" init -q
echo pinned > "$tmp/remote/SKILL.md"
mkdir -p "$tmp/remote/bundles/coach/refs"
echo guidance > "$tmp/remote/bundles/coach/SKILL.md"
echo notes > "$tmp/remote/bundles/coach/refs/example"
git -C "$tmp/remote" add .
git -C "$tmp/remote" -c user.name=Test -c user.email=example@example.com commit -qm init
"$bin" skill add "file://$tmp/remote" --ref HEAD --path bundles/coach
jq -e '.skills.coach.path=="bundles/coach"' space.json
if PATH=/nonexistent "$bin" doctor --json > result; then exit 1; fi
jq -e '.error|contains("Git")' result
"$bin" skill sync
cmp "$tmp/remote/bundles/coach/refs/example" .agents/skills/coach/refs/example
PATH=/nonexistent "$bin" doctor
echo PRIVATE > .agents/skills/coach/refs/example
PATH=/nonexistent "$bin" plan --diff --json > result
jq -e 'any(.items[];.status=="conflict" and .path==".agents/skills/coach/refs/example")' result
if grep -q PRIVATE result; then exit 1; fi
"$bin" skill remove coach
"$bin" skill add "file://$tmp/remote" --ref HEAD
mkdir "$tmp/partial"
cp space.json "$tmp/partial/"
cp -R skills "$tmp/partial/"
"$bin" sync "$tmp/partial" --directories-only --json > result
jq -e 'any(.items[]; .path=="meetings" and .status=="created") and
  any(.items[]; .path==".agents/skills/remote/" and .status=="deferred") and
  any(.items[]; .path==".agents/skills/spaces-cli/SKILL.md" and .status=="deferred")' result
[[ -d "$tmp/partial/meetings" && ! -e "$tmp/partial/.agents" ]]
echo later > "$tmp/remote/SKILL.md"
git -C "$tmp/remote" -c user.name=Test -c user.email=example@example.com commit -qam changed
"$bin" skill sync
grep pinned .agents/skills/remote/SKILL.md
XDG_STATE_HOME="$tmp/unused" "$bin" skill list --json | jq -e 'any(.items[];.name=="remote" and .status=="unverified")'
mv "$tmp/remote" "$tmp/disconnected"
"$bin" skill sync
"$bin" sync
grep pinned .agents/skills/remote/SKILL.md
echo local > .agents/skills/remote/SKILL.md
if "$bin" skill sync --json > failure; then exit 1; fi
jq -e '.errorCode=="skill_fetch"' failure
grep local .agents/skills/remote/SKILL.md
mv "$tmp/disconnected" "$tmp/remote"
if "$bin" sync; then exit 1; fi
grep local .agents/skills/remote/SKILL.md
rm .agents/skills/remote/SKILL.md
"$bin" sync
grep pinned .agents/skills/remote/SKILL.md
jq 'del(.conventions.decisions.skill)' space.json > next && mv next space.json
"$bin" sync --json | jq -e 'any(.items[]; .path==".agents/skills/spaces-decisions/refs/a" and .status=="retained")'
grep 'spaces decision create' .agents/skills/spaces-decisions/SKILL.md
[[ -e .agents/skills/spaces-decisions/refs/a ]]
"$bin" check
