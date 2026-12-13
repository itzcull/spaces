#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 2 ]]; then
  echo "Usage: bash packaging/build.sh TARGET NEW_DIRECTORY" >&2
  exit 2
fi
target=$1
case "$target" in
  darwin-arm64|linux-amd64|linux-arm64) ;;
  *) echo "Unsupported target: $target" >&2; exit 2 ;;
esac

mkdir -- "$2"
dist=$(cd "$2" && pwd -P)
cd "$(dirname "$0")/.."
version=$(<cli/version.txt)
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-z0-9.]+)?$ ]]; then
  echo "Invalid version in cli/version.txt" >&2
  exit 2
fi
name="spaces-$version-$target"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(
  cd cli
  GOOS=${target%-*} GOARCH=${target#*-} CGO_ENABLED=0 \
    go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$tmp/spaces" .
)
# Do not ship the builder's account or extended file attributes.
owner=(--owner=0 --group=0)
if [[ $(tar --version) == *bsdtar* ]]; then
  owner=(--uid 0 --gid 0 --uname root --gname root)
fi
COPYFILE_DISABLE=1 tar --format ustar "${owner[@]}" -czf "$dist/$name.tar.gz" -C "$tmp" spaces

if [[ $target == darwin-arm64 ]]; then
  hash=$(shasum -a 256 "$dist/$name.tar.gz" | cut -d ' ' -f1)
  sed -e "s/@VERSION@/$version/g" -e "s/@SHA256@/$hash/g" packaging/spaces.rb.in > "$dist/spaces.rb"
else
  config="$PWD/packaging/nfpm.yaml"
  GOBIN="$tmp" go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.46.1
  (
    cd "$tmp"
    export SPACES_ARCH=${target#linux-} SPACES_VERSION="$version"
    for format in deb rpm; do
      ./nfpm package --config "$config" --packager "$format" --target "$dist/$name.$format"
    done
  )
fi

(cd "$dist" && shasum -a 256 ./* > SHA256SUMS)
