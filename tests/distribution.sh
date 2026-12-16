#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
target=${1:?Expected darwin-arm64, linux-amd64 or linux-arm64}
dist=${2:?Expected package directory}
version=$(bash packaging/version.sh)
archive="spaces-$version-$target.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp" XDG_STATE_HOME="$tmp/state"
unset SPACES_REGISTRY

cd "$dist"
shasum -a 256 -c SHA256SUMS
test "$(tar -tzf "$archive")" = spaces
tar -tvzf "$archive" | grep -E ' root(/| +)root ' >/dev/null
tar -xzf "$archive" -C "$tmp"
test -x "$tmp/spaces"
if [[ $target == darwin-arm64 ]]; then
  ruby -c spaces.rb
  grep -Fq "$(shasum -a 256 "$archive" | cut -d ' ' -f1)" spaces.rb
else
  for format in deb rpm; do
    test -s "spaces-$version-$target.$format" || { echo "Missing $format package" >&2; exit 1; }
  done
fi
go version -m "$tmp/spaces" > "$tmp/build"
grep -q "GOOS=${target%-*}$" "$tmp/build"
grep -q "GOARCH=${target#*-}$" "$tmp/build"
grep -q 'CGO_ENABLED=0$' "$tmp/build"

if [[ $target == "$(go env GOHOSTOS)-$(go env GOHOSTARCH)" ]]; then
  test "$("$tmp/spaces" --version)" = "spaces $version"
  "$tmp/spaces" init "$tmp/study" >/dev/null
  "$tmp/spaces" check "$tmp/study"
fi
