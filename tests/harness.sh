#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export SPACES_REGISTRY="$tmp/registry.json"
export XDG_STATE_HOME="$tmp/state"
if [[ -z ${SPACES_CLI:-} ]]; then
  SPACES_CLI="$tmp/spaces"
  (cd cli && go build -o "$SPACES_CLI" .)
fi
spaces() { "$SPACES_CLI" "$@"; }
expect() {
  local code=$1 result=0
  shift
  spaces "$@" >"$tmp/out" 2>"$tmp/err" || result=$?
  if [[ $result != "$code" ]]; then
    echo "$*: expected $code, got $result" >&2
    head "$tmp/out" "$tmp/err" >&2
    exit 1
  fi
}
