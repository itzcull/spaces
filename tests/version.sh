#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/packaging"
cp packaging/version.sh "$tmp/packaging/"
cd "$tmp"
version() { bash packaging/version.sh; }

[[ $(version) == 0.0.0-dev ]]
git init -q
git config user.name Test
git config user.email test@example.invalid
git config commit.gpgsign false
git config tag.gpgsign false
git add packaging
git commit -qm initial
[[ $(version) == 0.0.0-dev.g* ]]

git tag v1.0.0-rc.1
[[ $(version) == 1.0.0-rc.1 ]]
git commit --allow-empty -qm candidate
[[ $(version) == 1.0.0-rc.1.1.g* ]]

git tag v1.0.0
[[ $(version) == 1.0.0 ]]
echo change > tracked
git add tracked
[[ $(version) == 1.0.1-dev.0.g*.dirty ]]
git commit -qm change
[[ $(version) == "1.0.1-dev.1.g$(git rev-parse --short=12 HEAD)" ]]
