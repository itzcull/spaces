#!/bin/sh
set -eu

: "${WORKER_NAME:?Set the Worker name}"
: "${SITE_DOMAIN:?Set the site hostname without https://}"

case "$*" in
  --dry-run) ;;
  "")
    : "${CLOUDFLARE_ACCOUNT_ID:?Set the Cloudflare account ID}"
    : "${CLOUDFLARE_API_TOKEN:?Set the Cloudflare API token}"
    ;;
  *) echo "Usage: pnpm run deploy [--dry-run]" >&2; exit 2 ;;
esac

exec wrangler deploy --name "$WORKER_NAME" --domain "$SITE_DOMAIN" "$@"
