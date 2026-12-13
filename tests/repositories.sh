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
remote="$tmp/project"
git init -q -b main "$remote"
commit() {
  git -C "$remote" add .
  git -C "$remote" -c user.name=test -c user.email=test@example.com commit -qm update
}
echo first > "$remote/note"
commit
"$bin" adopt
"$bin" repo add "file://$remote"
"$bin" repo list --json | jq -e '.items[0].branch=="main"'
"$bin" plan | grep 'clone repos/project'
[[ ! -d repos ]]
PATH=/nonexistent "$bin" sync --directories-only --json | jq -e 'any(.items[]; .path=="repos/project" and .status=="deferred")'
[[ ! -d repos/project ]]
"$bin" sync
grep first repos/project/note
mkdir "$tmp/other"
cp repos/project/note "$tmp/other/"
git -C repos/project config core.worktree "$tmp/other"
"$bin" repo status --json | jq -e '.items[0].status=="unsafe"'
git -C repos/project config --unset core.worktree
echo second > "$remote/note"
commit
before=$(git -C repos/project rev-parse HEAD)
after=$(git -C "$remote" rev-parse HEAD)
"$bin" plan --json | jq -e 'any(.items[]; .path=="repos/project" and .status=="fetch" and .mayFastForward)'
[[ $(git -C repos/project rev-parse origin/main) == "$before" ]]
"$bin" repo sync --json | jq -e --arg old "$before" --arg new "$after" 'any(.items[]; .status=="advanced" and .before==$old and .after==$new)'
grep second repos/project/note
mv "$remote" "$tmp/offline"
if "$bin" repo sync --json > failure; then exit 1; fi
jq -e '.errorCode=="repo_fetch"' failure
mv "$tmp/offline" "$remote"
echo cache > repos/project/.git/info/exclude
echo private > repos/project/cache
echo public > "$remote/cache"
commit
if "$bin" repo sync --json > failure; then exit 1; fi
jq -e '.errorCode=="repo_ignored_conflict" and (.error|contains("cache"))' failure
"$bin" plan --json | jq -e 'any(.items[]; .status=="blocked" and .conflictPath=="cache")'
grep private repos/project/cache
[[ $(git -C repos/project rev-parse HEAD) == "$after" ]]
git clone -q --bare "$remote" "$tmp/alpha"
"$bin" repo add "file://$tmp/alpha" --branch main
if "$bin" repo sync --json > failure; then exit 1; fi
jq -e '.details.path=="repos/project" and .details.conflictPath=="cache"' failure
[[ ! -e repos/alpha ]]
"$bin" repo remove alpha
mv repos/project/cache "$tmp/private"
"$bin" plan --json | jq -e 'any(.items[]; .path=="repos/project" and .status=="fast-forward")'
if "$bin" check --json > drift; then exit 1; else [[ $? == 1 ]]; fi
jq -e '.outcome=="drift" and any(.items[]; .path=="repos/project" and .status=="behind")' drift
[[ $(git -C repos/project rev-parse HEAD) == "$after" ]]
"$bin" repo sync
grep public repos/project/cache
git -C repos/project switch -qc feature
echo third > "$remote/note"
commit
"$bin" repo sync
grep second repos/project/note
git -C repos/project switch -q main
echo mine > repos/project/local
"$bin" repo status | grep dirty
"$bin" repo status --json | jq -e '.items[0].untracked and (.items[0].tracked|not)'
echo change >> repos/project/note
"$bin" repo status --json | jq -e '.items[0].untracked and .items[0].tracked'
git -C repos/project restore note
"$bin" sync --json | jq -e 'any(.items[]; .status=="dirty" and .skipped)'
grep second repos/project/note
rm repos/project/local
git -C repos/project switch -q --detach
"$bin" repo sync | grep detached
git -C repos/project switch -q main
git -C repos/project remote set-url origin "file://$tmp/other"
if "$bin" repo sync; then exit 1; fi
git -C repos/project remote set-url origin "file://$remote"
echo mine > repos/project/local
git -C repos/project add local
git -C repos/project -c user.name=test -c user.email=test@example.com commit -qm local
head=$(git -C repos/project rev-parse HEAD)
git -C repos/project fetch -q
"$bin" repo sync | grep diverged
[[ $(git -C repos/project rev-parse HEAD) == "$head" ]]
"$bin" repo remove project
grep mine repos/project/local
"$bin" repo list --json | jq -e '.items==[]'
if "$bin" repo add https://token@example.org/team/code.git --branch main --json >result; then exit 1; fi
if grep -q token result; then exit 1; fi

# A remote that becomes a space needs its own declaration and ownership.
"$bin" init "$tmp/follower"
cd "$tmp/follower"
"$bin" repo add "file://$remote" --branch main
"$bin" repo sync
before=$(git -C repos/project rev-parse HEAD)
echo '{}' > "$remote/space.json"
commit
if "$bin" repo sync; then exit 1; fi
[[ $(git -C repos/project rev-parse HEAD) == "$before" && ! -e repos/project/space.json ]]
"$bin" plan --json | jq -e 'any(.items[]; .path=="repos/project" and .status=="blocked" and .conflictPath=="space.json")'
if "$bin" sync; then exit 1; fi
[[ ! -e repos/project/space.json ]]
