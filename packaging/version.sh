#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# A source archive must not inherit tags from a parent repository.
if [[ ! -e .git ]]; then
  echo 0.0.0-dev
  exit
fi

description=$(git describe --tags --match 'v[0-9]*.[0-9]*.[0-9]*' --always --long --abbrev=12 --dirty)
if [[ $description =~ ^([0-9a-f]+)(-dirty)?$ ]]; then
  echo "0.0.0-dev.g${BASH_REMATCH[1]}${BASH_REMATCH[2]//-/.}"
  exit
fi

pattern='^v([0-9]+\.[0-9]+\.)([0-9]+)(-[a-z0-9.]+)?-([0-9]+)-(g[0-9a-f]+)(-dirty)?$'
if [[ ! $description =~ $pattern ]]; then
  echo "Invalid Spaces version: $description" >&2
  exit 2
fi
prefix=${BASH_REMATCH[1]}
patch=${BASH_REMATCH[2]}
suffix=${BASH_REMATCH[3]}
count=${BASH_REMATCH[4]}
revision=${BASH_REMATCH[5]}
dirty=${BASH_REMATCH[6]}

if [[ $count == 0 && -z $dirty ]]; then
  echo "$prefix$patch$suffix"
else
  # Development packages must sort after the last release, not before it.
  if [[ -z $suffix ]]; then
    patch=$((10#$patch + 1))
    suffix=-dev
  fi
  echo "$prefix$patch$suffix.$count.$revision${dirty//-/.}"
fi
