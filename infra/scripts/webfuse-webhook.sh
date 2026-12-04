#!/usr/bin/env bash
# Makes sure the nosey webhook exists on the Webfuse Space with the categories
# the backend handles. A second run finds it and changes nothing.
#
# API: https://webfuse.com/api/schema/ (Space Webhook). Events:
# https://dev.webfu.se/webhooks/
#
# Needs: WEBFUSE_API_BASE, WEBFUSE_SPACE_ID, WEBFUSE_SPACE_KEY, BACKEND_PUBLIC_URL.
# DRY_RUN=1 runs the read-only lookup and prints the request it would send.
#
# client_log_added carries the key events the extension writes with log()
# (architecture/BACKEND.md, Events from the audit log).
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

categories='["space.session.client_log_added", "space.session.ended", "space.session.started"]'

# The list is paginated. Every page is read, so a match on a later page is
# also found.
existing=""
page=1
while [[ -n "$page" ]]; do
  body="$(api "${webhooks_url}?page=${page}&page_size=100")"
  existing="$(jq -c --arg url "$target_url" 'first(.results[] | select(.url == $url)) // empty' <<<"$body")"
  [[ -n "$existing" ]] && break
  page="$(jq -r '.next_page_number // empty' <<<"$body")"
done

send() {
  local method="$1" url="$2" payload="$3"
  if [[ "${DRY_RUN:-0}" == "1" ]]; then
    echo "DRY_RUN: would $method $url"
    echo "$payload"
    return
  fi
  api --request "$method" --header 'Content-Type: application/json' --data "$payload" "$url" |
    jq '{id, name, url, enabled, categories}'
}

if [[ -n "$existing" ]]; then
  if jq -e --argjson want "$categories" '(.categories | sort) == ($want | sort)' <<<"$existing" >/dev/null; then
    echo "Webhook for $target_url has the categories. Nothing to do."
    exit 0
  fi
  id="$(jq -r '.id' <<<"$existing")"
  send PATCH "${webhooks_url}${id}/" "$(jq -n --argjson c "$categories" '{categories: $c}')"
  exit 0
fi

send POST "$webhooks_url" "$(jq -n --arg url "$target_url" --argjson c "$categories" '{
  name: "nosey",
  url: $url,
  enabled: true,
  ssl_verification: true,
  categories: $c
}')"
