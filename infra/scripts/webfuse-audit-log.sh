#!/usr/bin/env bash
# Makes sure the Audit Log App is on in the Webfuse Space. Without it, log()
# writes no client log and Webfuse sends no client_log_added webhook
# (https://dev.webfu.se/audit-log-app/). A second run changes nothing.
#
# API: https://webfuse.com/api/schema/ (Space Internal Apps, Storage).
# Needs: WEBFUSE_API_BASE, WEBFUSE_SPACE_ID, WEBFUSE_SPACE_KEY.
# DRY_RUN=1 runs the read-only lookups and prints the request it would send.
set -euo pipefail

: "${WEBFUSE_API_BASE:?WEBFUSE_API_BASE is not set}"
: "${WEBFUSE_SPACE_ID:?WEBFUSE_SPACE_ID is not set}"
: "${WEBFUSE_SPACE_KEY:?WEBFUSE_SPACE_KEY is not set}"

if [[ ! "$WEBFUSE_SPACE_ID" =~ ^[0-9]+$ ]]; then
  echo "WEBFUSE_SPACE_ID must be numeric" >&2
  exit 1
fi

for tool in curl jq; do
  command -v "$tool" >/dev/null || { echo "$tool is required" >&2; exit 1; }
done

space_url="${WEBFUSE_API_BASE%/}/api/spaces/${WEBFUSE_SPACE_ID}"

# The key goes to curl on stdin, not in argv, so other users of the machine
# cannot read it in the process list.
api() {
  printf 'Authorization: Token %s\n' "$WEBFUSE_SPACE_KEY" |
    curl --fail-with-body --silent --show-error --proto '=https' \
      --header @- --header 'Accept: application/json' "$@"
}

send() {
  local method="$1" url="$2" payload="$3"
  if [[ "${DRY_RUN:-0}" == "1" ]]; then
    echo "DRY_RUN: would $method $url"
    echo "$payload"
    return
  fi
  api --request "$method" --header 'Content-Type: application/json' --data "$payload" "$url" |
    jq '{id, type, storage, config}'
}

# An empty event list records every event type.
config='{"audit_logs_enabled": true, "audit_log_events": []}'

app="$(api "${space_url}/apps/?page_size=100" | jq -c 'first(.results[] | select(.type == "audit_log")) // empty')"
if [[ -n "$app" ]]; then
  if jq -e '.config.audit_logs_enabled == true' <<<"$app" >/dev/null; then
    echo "The Audit Log App is on. Nothing to do."
    exit 0
  fi
  send PATCH "${space_url}/apps/$(jq -r '.id' <<<"$app")/" "$(jq -n --argjson c "$config" '{config: $c}')"
  exit 0
fi

# The app saves the log files in the storage app of the Space. The extension
# deploy needs exactly one storage app too.
storages="$(api "${space_url}/storages/")"
count="$(jq 'if type == "array" then length else (.results | length) end' <<<"$storages")"
if [[ "$count" != "1" ]]; then
  echo "expected exactly one storage app, found $count" >&2
  exit 1
fi
storage_id="$(jq -r 'if type == "array" then .[0].id else .results[0].id end' <<<"$storages")"
send POST "${space_url}/apps/" "$(jq -n --argjson c "$config" --argjson s "$storage_id" '{type: "audit_log", storage: $s, config: $c}')"
