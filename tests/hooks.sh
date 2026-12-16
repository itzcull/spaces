#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
PATH="$(dirname "$SPACES_CLI"):$PATH"
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR

root="$tmp/project space"
mkdir "$root"
git -C "$root" init -q --template=
git -C "$root" config user.name Test
git -C "$root" config user.email test@example.invalid
cd "$root"
hook=.git/hooks/pre-commit
expect 2 hooks install
[[ ! -e $hook ]]
echo '{"version":1,"name":"project","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}' > spaces.json
spaces init ./notes
expect 0 hooks install --json
jq -e '.code == 0' "$tmp/out"
[[ -x $hook ]]
expect 0 hooks install "$root"
git add spaces.json notes
git commit -qm valid
before=$(git rev-parse HEAD)

# Git must check the working tree, including unstaged changes in a nested space.
touch notes/unexpected.txt
if git commit -qm invalid --allow-empty >"$tmp/log" 2>&1; then
  echo "Git accepted a change with an unexpected file" >&2
  exit 1
fi
grep -q 'unexpected.txt' "$tmp/log"
[[ $(git rev-parse HEAD) == "$before" ]]
expect 2 hooks install notes
echo invalid > spaces.json
expect 2 hooks install
rm spaces.json
expect 0 hooks uninstall
[[ ! -e $hook ]]
expect 0 hooks uninstall
git commit -qm unchecked --allow-empty

git restore spaces.json
cp spaces.json "$tmp/spaces.json"
expect 2 hooks install "$tmp"

# Preserve user hooks, edited Spaces hooks and symbolic links.
mkdir -p .git/hooks
echo 'custom check' > "$hook"
for action in install uninstall; do
  expect 2 hooks "$action"
  [[ $(<"$hook") == "custom check" ]]
done
rm "$hook"
expect 0 hooks install
echo '# local change' >> "$hook"
cp "$hook" "$tmp/edited"
expect 2 hooks uninstall --json
jq -e '.errorCode=="resource_conflict"' "$tmp/out"
cmp "$hook" "$tmp/edited"
mv "$hook" "$tmp/user-hook"
ln -s "$tmp/user-hook" "$hook"
expect 2 hooks install
expect 2 hooks uninstall
[[ -L $hook ]]
cmp "$tmp/user-hook" "$tmp/edited"
unlink "$hook"

# A configured hooks directory can affect other repositories.
git config core.hooksPath "$tmp/shared"
expect 2 hooks install
[[ ! -e "$tmp/shared" && ! -e $hook ]]
git config --unset core.hooksPath
mv .git/hooks "$tmp/shared"
ln -s "$tmp/shared" .git/hooks
expect 2 hooks install
[[ ! -e "$tmp/shared/pre-commit" ]]
