#!/usr/bin/env bash
# Registers the nosey webhook on the Webfuse Space, once. A second run finds
# the webhook and changes nothing.
#
# API: https://webfuse.com/api/schema/ (Space Webhook). Events:
# https://dev.webfu.se/webhooks/
#
# Needs: WEBFUSE_API_BASE, WEBFUSE_SPACE_ID, WEBFUSE_SPACE_KEY, BACKEND_PUBLIC_URL.
# DRY_RUN=1 runs the read-only lookup and prints the request it would send.
set -euo pipefail

: "${WEBFUSE_API_BASE:?WEBFUSE_API_BASE is not set}"
: "${WEBFUSE_SPACE_ID:?WEBFUSE_SPACE_ID is not set}"
: "${WEBFUSE_SPACE_KEY:?WEBFUSE_SPACE_KEY is not set}"
: "${BACKEND_PUBLIC_URL:?BACKEND_PUBLIC_URL is not set}"

if [[ ! "$WEBFUSE_SPACE_ID" =~ ^[0-9]+$ ]]; then
  echo "WEBFUSE_SPACE_ID must be numeric" >&2
  exit 1
fi

for tool in curl jq; do
  command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 1; }
done

webhooks_url="${WEBFUSE_API_BASE%/}/api/spaces/${WEBFUSE_SPACE_ID}/webhooks/"
target_url="${BACKEND_PUBLIC_URL%/}/webhooks/webfuse"

# The key goes to curl on stdin, not in argv, so other users of the machine
# cannot read it in the process list.
api() {
  printf 'Authorization: Token %s\n' "$WEBFUSE_SPACE_KEY" |
    curl --fail-with-body --silent --show-error --proto '=https' \
      --header @- --header 'Accept: application/json' "$@"
}

# The list is paginated. Every page is read, so a match on a later page is
# also found.
page=1
while [[ -n "$page" ]]; do
  body="$(api "${webhooks_url}?page=${page}&page_size=100")"
  if jq -e --arg url "$target_url" 'any(.results[]; .url == $url)' <<<"$body" >/dev/null; then
    echo "Webhook for $target_url exists. Nothing to do."
    exit 0
  fi
  page="$(jq -r '.next_page_number // empty' <<<"$body")"
done

payload="$(jq -n --arg url "$target_url" '{
  name: "nosey",
  url: $url,
  enabled: true,
  ssl_verification: true,
  categories: ["space.session.started", "space.session.ended"]
}')"

if [[ "${DRY_RUN:-0}" == "1" ]]; then
  echo "DRY_RUN: would POST $webhooks_url"
  echo "$payload"
  exit 0
fi

api --request POST --header 'Content-Type: application/json' --data "$payload" "$webhooks_url" |
  jq '{id, name, url, enabled, categories}'
