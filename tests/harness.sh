#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export SPACES_REGISTRY="$tmp/registry.json"
export XDG_STATE_HOME="$tmp/state"
export NIX_PATH="nixpkgs=$(nix eval --impure --offline --raw --expr '(builtins.getFlake (toString ./.)).inputs.nixpkgs.outPath')"
if [[ -z ${SPACES_CLI:-} ]]; then
  SPACES_CLI="$tmp/spaces"
  printf '#!/bin/sh\nexec python3 -B "%s/cli/spaces.py" "$@"\n' "$PWD" > "$SPACES_CLI"
  chmod +x "$SPACES_CLI"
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
