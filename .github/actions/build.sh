#!/usr/bin/env bash
set -euo pipefail

# Resolve the module from the action, never from the caller's checkout.
export GOWORK=off
go -C "$(dirname "$0")/../.." build -mod=readonly -buildvcs=false -o "$1/spaces" .
