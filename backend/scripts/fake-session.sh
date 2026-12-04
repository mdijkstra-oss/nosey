#!/usr/bin/env bash
# Sends a signed space.session.started webhook and about ten ingest events, so
# the dashboard has data without Webfuse. ENDED=1 also sends the ended webhook.
#
# Env: WEBFUSE_WEBHOOK_SECRET (required; read from backend/.env when unset), BASE_URL (default http://localhost:8080),
#      SESSION_ID, SPACE_ID, EVENT_DELAY (seconds between events, default 1), ENDED.
#
# The secret is on the openssl command line while it runs, so it shows in the
# process list of this machine. Run it on a machine you trust.
set -euo pipefail

env_file="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/.env"
if [[ -z ${WEBFUSE_WEBHOOK_SECRET:-} && -f $env_file ]]; then
  set -a
  # shellcheck source=/dev/null
  source "$env_file"
  set +a
fi
: "${WEBFUSE_WEBHOOK_SECRET:?set WEBFUSE_WEBHOOK_SECRET}"
BASE_URL="${BASE_URL:-http://localhost:8080}"
SPACE_ID="${SPACE_ID:-4933}"
EVENT_DELAY="${EVENT_DELAY:-1}"
SITE="https://shop.example.com"

uuid() {
  if command -v uuidgen >/dev/null 2>&1; then
    uuidgen | tr '[:upper:]' '[:lower:]'
  else
    cat /proc/sys/kernel/random/uuid
  fi
}

# BSD date has no sub-second format, so a counter fills the milliseconds and
# keeps events of one second in send order. Call it directly, not in $(…), so
# the counter survives.
tick=0
stamp() {
  STAMP=$(printf '%s.%03dZ' "$(date -u +%Y-%m-%dT%H:%M:%S)" "$((tick % 1000))")
  tick=$((tick + 1))
}

SESSION_ID="${SESSION_ID:-fake$(uuid | tr -d '-' | cut -c1-21)}"
stamp
STARTED_AT=$STAMP

# Webfuse sends the body gzipped and signs the plain JSON (BACKEND.md, Signature check).
send_webhook() {
  local category=$1 data=$2 body signature status
  stamp
  body=$(printf '{"category":"%s","created_at":"%s","sequence_id":"%s","data":%s}' \
    "$category" "$STAMP" "$(uuid)" "$data")
  signature=$(printf '%s' "$body" | openssl dgst -sha256 -hmac "$WEBFUSE_WEBHOOK_SECRET" | awk '{print $NF}')
  status=$(printf '%s' "$body" | gzip -c | curl -sS -o /dev/null -w '%{http_code}' \
    -X POST "$BASE_URL/webhooks/webfuse" \
    -H 'Content-Type: application/json' \
    -H 'User-Agent: webfuse-webhooks/1.0' \
    -H "webhook-signature: $signature" \
    --data-binary @-)
  if [[ $status != 200 ]]; then
    echo "webhook $category: HTTP $status" >&2
    exit 1
  fi
  echo "webhook $category: $status"
}

send_event() {
  local body=$1 status
  status=$(curl -sS -o /dev/null -w '%{http_code}' \
    -X POST "$BASE_URL/v1/events" \
    -H 'Content-Type: application/json' \
    -H "X-Session-Id: $SESSION_ID" \
    -H "X-Sent-At: $STAMP" \
    --data-binary "$body")
  if [[ $status != 201 ]]; then
    echo "event $body: HTTP $status" >&2
    exit 1
  fi
  echo "event $status: $body"
  sleep "$EVENT_DELAY"
}

navigation() {
  stamp
  send_event "$(printf '{"id":"%s","kind":"navigation","at":"%s","url":"%s"}' "$(uuid)" "$STAMP" "$1")"
}

form_submitted() {
  stamp
  send_event "$(printf '{"id":"%s","kind":"form_submitted","at":"%s","url":"%s","form":{"id":"%s","name":"%s","action":"%s","method":"post","field_count":%s}}' \
    "$(uuid)" "$STAMP" "$1" "$2" "$2" "$3" "$4")"
}

send_webhook space.session.started \
  "$(printf '{"session_id":"%s","space_id":%s,"started_at":"%s","duration":null,"link":"https://example.invalid/s/%s"}' \
    "$SESSION_ID" "$SPACE_ID" "$STARTED_AT" "$SESSION_ID")"

navigation "$SITE/"
navigation "$SITE/products/shoes"
navigation "$SITE/products/48213"
navigation "$SITE/cart"
navigation "$SITE/checkout?step=1&coupon=SAVE10"
# A single-page app changes the path with history.pushState; the extension still sends a navigation.
navigation "$SITE/checkout/shipping#address"
form_submitted "$SITE/checkout/shipping" shipping "$SITE/api/orders?token=fake-token" 7
navigation "$SITE/checkout/confirm"
navigation "$SITE/settings/profile"
navigation "$SITE/user/9f2c41aa/orders"

if [[ ${ENDED:-} == 1 ]]; then
  stamp
  send_webhook space.session.ended \
    "$(printf '{"session_id":"%s","space_id":%s,"started_at":"%s","end_time":"%s"}' \
      "$SESSION_ID" "$SPACE_ID" "$STARTED_AT" "$STAMP")"
fi

echo "session: $SESSION_ID"
