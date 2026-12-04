#!/usr/bin/env bash
# Starts the gateway image between two stub upstreams and checks every route
# of GATEWAY.md (Routes): who needs the login, where each request goes, and
# which headers reach the upstream. Needs Docker and curl.
set -euo pipefail

gateway_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
run_id="nosey-gateway-test-$$"
image="$run_id:latest"
network="$run_id"
password="test-password"

cleanup() {
  docker rm -f "$run_id-gateway" "$run_id-backend" "$run_id-web" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
  docker image rm "$image" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker build --quiet --tag "$image" "$gateway_dir" >/dev/null
docker network create "$network" >/dev/null

# Each stub answers with its name and the request headers the gateway set.
stub='respond "{env.NAME} {method} {path} xff=[{header.X-Forwarded-For}] auth=[{header.Authorization}] host=[{host}]"'
for name in backend web; do
  docker run --detach --name "$run_id-$name" --network "$network" --env NAME="$name" \
    caddy:2.11-alpine sh -c "printf ':80 {\n%s\n}\n' '$stub' > /tmp/Caddyfile && caddy run --config /tmp/Caddyfile" >/dev/null
done

hash="$(docker run --rm "$image" caddy hash-password --plaintext "$password")"
docker run --detach --name "$run_id-gateway" --network "$network" --publish 127.0.0.1::8080 \
  --env BACKEND_PRIVATE_URL="http://$run_id-backend" \
  --env WEB_PRIVATE_URL="http://$run_id-web" \
  --env GATEWAY_BASIC_AUTH_USER=nosey \
  --env GATEWAY_BASIC_AUTH_HASH="$hash" \
  "$image" >/dev/null
base="http://$(docker port "$run_id-gateway" 8080/tcp | head -n 1)"

for _ in $(seq 50); do
  curl --silent --output /dev/null "$base/healthz" && break
  sleep 0.2
done

failures=0

# check <name> <status> <body substring> <curl arguments...>
check() {
  local name=$1 want_status=$2 want_body=$3 response status body
  shift 3
  response="$(curl --silent --show-error --write-out '\n%{http_code}' "$@")"
  status="${response##*$'\n'}"
  body="${response%$'\n'*}"
  if [[ $status == "$want_status" && $body == *"$want_body"* ]]; then
    echo "ok   $name"
  else
    echo "FAIL $name: status $status, body $body" >&2
    failures=$((failures + 1))
  fi
}

login=(--user "nosey:$password")

check "health check needs no login" 200 "" "$base/healthz"
check "dashboard asks for the login" 401 'Www-Authenticate: Basic realm="nosey"' --include "$base/"
check "dashboard with a wrong password" 401 "" --user nosey:wrong "$base/"
check "dashboard with the login goes to web" 200 "web GET /" "${login[@]}" "$base/"
check "dashboard API asks for the login" 401 "" "$base/v1/sessions"
check "dashboard API with the login goes to the backend" 200 "backend GET /v1/sessions" "${login[@]}" "$base/v1/sessions"
check "stream with the login goes to the backend" 200 "backend GET /v1/events/stream" "${login[@]}" "$base/v1/events/stream"
check "API write with the login is refused" 405 "" "${login[@]}" --request DELETE "$base/v1/events"
check "API POST other than ingest is refused" 405 "" "${login[@]}" --request POST "$base/v1/sessions"
check "ingest needs no login" 200 "backend POST /v1/events" --request POST "$base/v1/events"
check "ingest preflight needs no login" 200 "backend OPTIONS /v1/events" --request OPTIONS "$base/v1/events"
check "webhook needs no login" 200 "backend POST /webhooks/webfuse" --request POST "$base/webhooks/webfuse"
check "webhook path with GET asks for the login" 401 "" "$base/webhooks/webfuse"
check "the backend gets only the client address" 200 "xff=[203.0.113.9]" \
  --header "X-Real-IP: 203.0.113.9" --header "X-Forwarded-For: 198.51.100.1" --request POST "$base/v1/events"
check "the backend gets no Authorization header" 200 "auth=[]" "${login[@]}" "$base/v1/sessions"
check "web gets no Authorization header" 200 "auth=[]" "${login[@]}" "$base/"
check "the upstream gets its own host name" 200 "host=[$run_id-backend]" "${login[@]}" "$base/v1/sessions"

if ((failures > 0)); then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "all checks passed"
