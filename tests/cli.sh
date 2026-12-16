#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
version=$(go version -m "$SPACES_CLI" | awk '$1 == "mod" {print $3}')
if [[ $version == "(devel)" ]]; then version=dev; fi
version=${version#v}
[[ $(spaces --version) == "spaces $version" ]]
spaces --version --json | jq -e --arg version "$version" '.data == ("spaces " + $version)' >/dev/null
spaces --help > "$tmp/help"
for group in skill repo decision meeting; do
  if grep -q "^$group " "$tmp/help"; then exit 1; fi
  expect 2 "$group"
  grep -q 'unknown command' "$tmp/err"
done
root="$tmp/research"
mkdir "$root"
echo '{"version":1,"name":"research","root":"root","types":{"root":{"kind":"folder","requires":{"repos":"empty","scratch":"empty"}},"empty":{"kind":"folder","accepts":[]}}}' >"$root/spaces.json"
[[ $(spaces list "$root") == "research $(cd "$root" && pwd -P)" ]]
spaces inspect "$root" | grep -q 'missing repos'
ln -s "$tmp" "$root/scratch"
spaces inspect "$root" | grep -q 'conflict scratch'
unlink "$root/scratch"
expect 1 check "$root"
mkdir "$root/repos" "$root/scratch"
expect 0 check "$root"
rmdir "$root/scratch"
spaces plan "$root" | grep -q '^mkdir scratch'
[[ ! -e $root/scratch && ! -e $XDG_STATE_HOME ]]
expect 0 init "$tmp/new"
jq -e '.types[.root]=={"kind":"folder","accepts":[]}' "$tmp/new/spaces.json"
expect 2 init "$tmp/new"
ln -s "$tmp" "$root/repos/link"
cp "$root/spaces.json" "$tmp/config"
echo '{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"first":"empty","repos":"repos"}},"empty":{"kind":"folder","accepts":[]},"repos":{"kind":"folder","requires":{"link":"link"}},"link":{"kind":"folder","requires":{"escape":"empty"}}}}' > "$root/spaces.json"
expect 2 config validate "$root"
expect 2 sync "$root"
[[ ! -e $root/first && ! -e $tmp/escape ]]
cp "$tmp/config" "$root/spaces.json"
expect 0 sync "$root"
expect 0 sync "$root"
[[ -d $root/scratch && ! -s $tmp/out ]]
mkdir "$tmp/existing"
echo original > "$tmp/existing/AGENTS.md"
expect 0 adopt "$tmp/existing"
[[ ! -d $tmp/existing/.agents && $(<"$tmp/existing/AGENTS.md") == original ]]
expect 2 adopt "$tmp/existing"
expect 0 sync "$tmp/existing"
expect 1 check "$tmp/existing"
grep -q "AGENTS.md: no_matching_type" "$tmp/out"
mkdir "$tmp/outside"
ln -s "$tmp/outside" "$tmp/link"
expect 2 sync "$tmp/link"
[[ ! -e $tmp/outside/spaces.json ]]
python3 - "$tmp/existing" "$SPACES_CLI" <<'PY'
import fcntl, json, os, subprocess, sys
directory = os.open(sys.argv[1], os.O_RDONLY)
fcntl.flock(directory, fcntl.LOCK_EX)
result = subprocess.run([sys.argv[2], "sync", sys.argv[1], "--json"], capture_output=True, timeout=5)
assert result.returncode == 2
failure = json.loads(result.stdout)
assert failure["errorCode"] == "lock_busy" and failure["retryable"]
PY
echo 'not JSON' > "$tmp/existing/spaces.json"
expect 2 check "$tmp/existing"
grep -q 'spaces.json' "$tmp/err"
