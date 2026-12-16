#!/usr/bin/env bash
# Run the Linux binary in a disposable filesystem without host mounts.
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
arch=$(docker info --format '{{.Architecture}}')
case "$arch" in
  aarch64|arm64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) exit 2 ;;
esac
(cd cli && GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -o "$tmp/spaces" .)
tar -C "$tmp" -cf - spaces | docker run --rm -i --network none --pull never alpine:latest sh -eu -c '
  cd /tmp
  tar xf -
  export PATH=/tmp:$PATH XDG_STATE_HOME=/tmp/state
  uname -sm
  echo "{\"version\":1,\"name\":\"study\",\"folders\":{\"meetings\":{\"path\":\"meetings\",\"accepts\":[\"note\"]}},\"contentTypes\":{\"note\":{\"extensions\":[\"md\"],\"name\":\"a\"}}}" > input
  spaces init study --config input
  cd study
  echo body > meetings/a.md
  echo "{\"version\":1,\"name\":\"study\",\"folders\":{\"meetings\":{\"path\":\"notes\",\"accepts\":[\"note\"]}},\"contentTypes\":{\"note\":{\"extensions\":[\"md\"],\"name\":\"a\"}}}" > spaces.json
  spaces migration generate Move
  spaces migration plan
  spaces migration apply
  test -f notes/a.md
  spaces check
  spaces migration rollback
  test -f meetings/a.md
  spaces migration apply
  spaces doctor
'
