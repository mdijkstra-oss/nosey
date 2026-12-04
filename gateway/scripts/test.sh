#!/usr/bin/env bash
# Starts the gateway image between two stub upstreams, the backend and the web
# bucket, and checks every route in gateway/Caddyfile: who needs the login,
# where each request goes, which headers reach the upstream, which headers the
# dashboard gets, and that SSE is not buffered. Needs Docker and curl.
set -euo pipefail

gateway_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
run_id="nosey-gateway-test-$$"
image="$run_id:latest"
network="$run_id"
password="test-password"
stub_dir="$(mktemp -d)"

cleanup() {
  docker rm -f "$run_id-gateway" "$run_id-backend" "$run_id-web" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
  docker image rm "$image" >/dev/null 2>&1 || true
  rm -rf "$stub_dir"
}
trap cleanup EXIT

# Each stub answers with its name and the request headers the gateway set. It
# also sends its own Cache-Control, CSP, HSTS and nosniff, which the gateway
# must replace. The backend stub sends the stream path to an SSE server that
# sends one event and then holds the connection open.
cat >"$stub_dir/Caddyfile" <<'EOF'
:80 {
	handle /v1/big {
		header Content-Type application/json
		respond `{"pad":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`
	}
	handle /v1/events/stream {
		reverse_proxy localhost:81
	}
	handle {
		header Cache-Control "public, max-age=60"
		header Content-Security-Policy "default-src *"
		header Strict-Transport-Security max-age=1
		header X-Content-Type-Options nosniff
		respond "{env.NAME} {method} {path} xff=[{header.X-Forwarded-For}] auth=[{header.Authorization}] host=[{host}]"
	}
}
EOF
cat >"$stub_dir/sse.sh" <<'EOF'
#!/bin/sh
printf 'HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nCache-Control: no-cache\r\n\r\n'
printf 'event: tick\ndata: 1\n\n'
sleep 30
EOF
chmod +x "$stub_dir/sse.sh"

docker build --quiet --tag "$image" "$gateway_dir" >/dev/null
docker network create "$network" >/dev/null

for name in backend web; do
  docker run --detach --name "$run_id-$name" --network "$network" --env NAME="$name" \
    --volume "$stub_dir:/stub:ro" caddy:2.11-alpine \
    sh -c "nc -lk -p 81 -e /stub/sse.sh & caddy run --config /stub/Caddyfile --adapter caddyfile" >/dev/null
done

hash="$(docker run --rm "$image" caddy hash-password --plaintext "$password")"
docker run --detach --name "$run_id-gateway" --network "$network" --publish 127.0.0.1::8080 \
  --env BACKEND_PRIVATE_URL="http://$run_id-backend" \
  --env WEB_BUCKET_URL="http://$run_id-web" \
  --env GATEWAY_BASIC_AUTH_USER=nosey \
  --env GATEWAY_BASIC_AUTH_HASH="$hash" \
  "$image" >/dev/null
base="http://$(docker port "$run_id-gateway" 8080/tcp | head -n 1)"

for _ in $(seq 50); do
  curl --silent --output /dev/null "$base/healthz" && break
  sleep 0.2
done

failures=0
fail() {
  echo "FAIL $*" >&2
  failures=$((failures + 1))
}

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
    fail "$name: status $status, body $body"
  fi
}

# check_header <name> <header> <value> <curl arguments...>: the response has the
# header once, with exactly this value.
check_header() {
  local name=$1 header=$2 want=$3 got
  shift 3
  got="$(curl --silent --show-error --output /dev/null --dump-header - "$@" |
    tr -d '\r' | grep -i "^$header: " | cut -d' ' -f2- | paste -sd '|' -)" || true
  if [[ $got == "$want" ]]; then
    echo "ok   $name"
  else
    fail "$name: $header is [$got], want [$want]"
  fi
}

login=(--user "nosey:$password")
csp="default-src 'self'; connect-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"

check "health check needs no login" 200 "" "$base/healthz"
check "dashboard asks for the login" 401 'Www-Authenticate: Basic realm="nosey"' --include "$base/"
check "dashboard with a wrong password" 401 "" --user nosey:wrong "$base/"
check "dashboard with the login gets index.html from web" 200 "web GET /index.html " "${login[@]}" "$base/"
check "a deep link gets index.html from web" 200 "web GET /index.html " "${login[@]}" "$base/sessions/abc?kind=nav"
check "an asset goes to web unchanged" 200 "web GET /assets/index-1a2b3c.js " "${login[@]}" "$base/assets/index-1a2b3c.js"
check "an asset asks for the login" 401 "" "$base/assets/index-1a2b3c.js"
check "dashboard API asks for the login" 401 "" "$base/v1/sessions"
check "dashboard API with the login goes to the backend" 200 "backend GET /v1/sessions" "${login[@]}" "$base/v1/sessions"
check "API write with the login is refused" 405 "" "${login[@]}" --request DELETE "$base/v1/events"
check "API POST is refused" 405 "" "${login[@]}" --request POST "$base/v1/events"
check "API POST asks for the login" 401 "" --request POST "$base/v1/events"
check "webhook needs no login" 200 "backend POST /webhooks/webfuse" --request POST "$base/webhooks/webfuse"
check "webhook path with GET asks for the login" 401 "" "$base/webhooks/webfuse"
check "webhook with a query needs no login" 200 "backend POST /webhooks/webfuse" --request POST "$base/webhooks/webfuse?a=1"
check "webhook with a doubled slash asks for the login" 401 "" --request POST "$base//webhooks/webfuse"
check "webhook in upper case asks for the login" 401 "" --request POST "$base/WEBHOOKS/WEBFUSE"
check "webhook with a trailing slash asks for the login" 401 "" --request POST "$base/webhooks/webfuse/"
check "webhook with a dot segment asks for the login" 401 "" --request POST --path-as-is "$base/./webhooks/webfuse"
check "webhook with percent-encoding asks for the login" 401 "" --request POST "$base/webhooks/%77ebfuse"
check "a longer webhook path asks for the login" 401 "" --request POST "$base/webhooks/webfuse/x"
check "the backend gets no Authorization header" 200 "auth=[]" "${login[@]}" "$base/v1/sessions"
check "web gets no Authorization header" 200 "auth=[]" "${login[@]}" "$base/"
check "web gets its own host name" 200 "host=[$run_id-web]" "${login[@]}" "$base/"
check_header "a page is revalidated on every load" Cache-Control "no-cache" "${login[@]}" "$base/sessions/abc"
check_header "an asset is cached for a year" Cache-Control "private, max-age=31536000, immutable" "${login[@]}" "$base/assets/index-1a2b3c.js"
check_header "a page has the gateway CSP" Content-Security-Policy "$csp" "${login[@]}" "$base/"
check_header "an asset has the gateway CSP" Content-Security-Policy "$csp" "${login[@]}" "$base/assets/index-1a2b3c.js"
# every_answer <name> <curl arguments...>: the two site-level headers.
every_answer() {
  local name=$1
  shift
  check_header "$name has HSTS" Strict-Transport-Security "max-age=31536000" "$@"
  check_header "$name has nosniff" X-Content-Type-Options "nosniff" "$@"
}
every_answer "the health check" "$base/healthz"
every_answer "a 401" "$base/"
every_answer "a 405" "${login[@]}" --request POST "$base/v1/events"
every_answer "a page" "${login[@]}" "$base/"
every_answer "an asset" "${login[@]}" "$base/assets/index-1a2b3c.js"
every_answer "an API answer" "${login[@]}" "$base/v1/sessions"
every_answer "a webhook answer" --request POST "$base/webhooks/webfuse"
check_header "a page has no referrer" Referrer-Policy "no-referrer" "${login[@]}" "$base/"
check_header "a JSON response is compressed" Content-Encoding "gzip" --header "Accept-Encoding: gzip" "${login[@]}" "$base/v1/big"
check_header "the stream is not compressed" Content-Encoding "" --max-time 2 --header "Accept-Encoding: gzip" "${login[@]}" "$base/v1/events/stream"
check "the upstream gets its own host name" 200 "host=[$run_id-backend]" "${login[@]}" "$base/v1/sessions"

# curl exits 28 at --max-time, so the stream was still open when the event arrived.
stream_exit=0
stream="$(curl --silent --no-buffer --max-time 3 --header "Accept-Encoding: gzip" "${login[@]}" "$base/v1/events/stream")" || stream_exit=$?
if [[ $stream_exit == 28 && $stream == *"event: tick"* ]]; then
  echo "ok   SSE event arrives while the stream stays open"
else
  fail "SSE event arrives while the stream stays open: curl exit $stream_exit, body $stream"
fi

if ((failures > 0)); then
  echo "$failures check(s) failed" >&2
  exit 1
fi
echo "all checks passed"
