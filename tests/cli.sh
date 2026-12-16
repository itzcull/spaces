#!/usr/bin/env bash
source "$(dirname "$0")/harness.sh"
version=$(<cli/version.txt)
[[ $(spaces --version) == "spaces $version" ]]
spaces --version --json | jq -e --arg version "$version" '.data == ("spaces " + $version)' >/dev/null
spaces --help > "$tmp/help"
for group in skill repo decision meeting; do
  if grep -q "^$group " "$tmp/help"; then exit 1; fi
  expect 2 "$group"
  grep -q 'unknown command' "$tmp/err"
done
root="$tmp/research"
printf '{"study":{"root":"%s"}}\n' "$root" >"$SPACES_REGISTRY"
[[ $(spaces list) == "study $root" ]]
mkdir "$root"
echo '{}' >"$root/space.json"
spaces inspect study | grep -q 'missing repos'
ln -s "$tmp" "$root/scratch"
spaces inspect "$root" | grep -q 'conflict scratch'
unlink "$root/scratch"
expect 1 check study
mkdir "$root/repos" "$root/scratch"
expect 0 check study
rmdir "$root/scratch"
spaces plan study | grep -q '^mkdir scratch'
[[ ! -e $root/scratch && ! -e $XDG_STATE_HOME ]]
expect 0 init "$tmp/new" --template domain
[[ -d $tmp/new/decisions && -f $tmp/new/space.json ]]
expect 2 init "$tmp/new"
expect 2 init "$tmp/bad" --template nonexistent
[[ ! -e $tmp/bad ]]
ln -s "$tmp" "$root/repos/link"
echo '{"directories":["first","repos/link/escape"]}' > "$root/space.json"
expect 2 sync study
[[ ! -e $root/first && ! -e $tmp/escape ]]
echo '{}' > "$root/space.json"
expect 0 sync study
expect 0 sync study
[[ -d $root/scratch && ! -s $tmp/out ]]
echo '{"policies":{"rules":"one"},"files":{"guide":"a"}}' > "$root/space.json"
expect 0 sync study
[[ $(<"$root/policies/rules.md") == one ]]
echo '{"policies":{"rules":"two"},"files":{"guide":"b"}}' > "$root/space.json"
echo local > "$root/guide"
expect 2 sync study
[[ $(<"$root/guide") == local && $(<"$root/policies/rules.md") == one ]]
printf a > "$root/guide"
expect 0 sync study
[[ $(<"$root/guide") == b ]]
expect 0 check study
echo '{"files":{"guide":"b","local":"bad"}}' > "$root/space.json"
echo keep > "$root/local"
expect 2 sync study
[[ $(<"$root/local") == keep ]]
mkdir "$tmp/existing"
echo original > "$tmp/existing/AGENTS.md"
expect 0 adopt "$tmp/existing" --template maintenance
[[ ! -d $tmp/existing/.agents && $(<"$tmp/existing/AGENTS.md") == original ]]
expect 2 adopt "$tmp/existing"
expect 0 sync "$tmp/existing"
expect 0 check "$tmp/existing"
mkdir "$tmp/outside"
ln -s "$tmp/outside" "$tmp/link"
printf '{"external":{"root":"%s/link/space","home":"%s","manifest":{"directories":[],"files":{},"migrations":[]}}}' "$tmp" "$tmp" > "$SPACES_REGISTRY"
expect 2 sync external
[[ ! -d $tmp/outside/space ]]
python3 - "$tmp/existing" "$SPACES_CLI" <<'PY'
import fcntl, json, os, subprocess, sys
directory = os.open(sys.argv[1], os.O_RDONLY)
fcntl.flock(directory, fcntl.LOCK_EX)
result = subprocess.run([sys.argv[2], "sync", sys.argv[1], "--json"], capture_output=True, timeout=5)
assert result.returncode == 2
failure = json.loads(result.stdout)
assert failure["errorCode"] == "lock_busy" and failure["retryable"]
PY
echo 'not JSON' > "$tmp/existing/space.json"
expect 2 check "$tmp/existing"
grep -q 'space.json' "$tmp/err"

mkdir "$tmp/managed"
printf '{"host":{"root":"%s/managed","home":"%s","manifest":{"files":{},"directories":[],"migrations":[]}}}' "$tmp" "$tmp" > "$SPACES_REGISTRY"
expect 0 check host
expect 0 check "$tmp/managed"
(
  cd "$tmp/managed"
  spaces plan .
  spaces sync
  spaces check
)
expect 2 adopt "$tmp/managed"
[[ ! -e $tmp/managed/space.json ]]
expect 0 sync host

mkdir "$tmp/large"
python3 - "$tmp/large/space.json" <<'PY'
import json, sys
from pathlib import Path
Path(sys.argv[1]).write_text(json.dumps({"files": {"guide": "x" * 1048576}}))
PY
expect 0 sync "$tmp/large"
[[ $(wc -c < "$tmp/large/guide") -eq 1048576 ]]

mkdir "$tmp/preview"
echo '{"policies":{"review":"first"}}' > "$tmp/preview/space.json"
expect 0 plan "$tmp/preview" --diff
grep -q '^+first' "$tmp/out"
[[ ! -d $tmp/preview/policies ]]
expect 0 sync "$tmp/preview"
echo '{"policies":{"review":"second"}}' > "$tmp/preview/space.json"
expect 0 plan "$tmp/preview" --diff
grep -q '^-first' "$tmp/out"
grep -q '^+second' "$tmp/out"
[[ $(<"$tmp/preview/policies/review.md") == first ]]
expect 0 plan "$tmp/preview"
! grep -q 'second' "$tmp/out"
expect 2 sync "$tmp/preview" --diff
