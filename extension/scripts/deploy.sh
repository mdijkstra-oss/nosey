#!/usr/bin/env bash
# Builds the extension and uploads it to the Webfuse Space (architecture/EXTENSION.md, Deploy).
# Needs WEBFUSE_API_BASE, WEBFUSE_SPACE_ID, WEBFUSE_SPACE_KEY and BACKEND_PUBLIC_URL.
# WEBFUSE_EXTENSION_ID is optional. DRY_RUN=1 prints the requests and sends nothing.
set -euo pipefail

ext_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
zip_path="$ext_dir/nosey-extension.zip"
extension_name="nosey"
dry_run="${DRY_RUN:-0}"

# Local runs read extension/.env. CI has no such file and sets the environment instead.
if [[ -f "$ext_dir/.env" ]]; then
  set -a
  # shellcheck source=/dev/null
  source "$ext_dir/.env"
  set +a
fi

die() {
  echo "deploy: $*" >&2
  exit 1
}

for name in WEBFUSE_API_BASE WEBFUSE_SPACE_ID WEBFUSE_SPACE_KEY; do
  [[ -n "${!name:-}" ]] || die "$name is not set"
done
extension_id="${WEBFUSE_EXTENSION_ID:-}"

# The ids go into URL paths, so only plain id characters are accepted.
[[ "$WEBFUSE_SPACE_ID" =~ ^[0-9A-Za-z_-]+$ ]] || die "WEBFUSE_SPACE_ID has unexpected characters"
[[ -z "$extension_id" || "$extension_id" =~ ^[0-9A-Za-z_-]+$ ]] || die "WEBFUSE_EXTENSION_ID has unexpected characters"
[[ "$WEBFUSE_API_BASE" == https://* ]] || die "WEBFUSE_API_BASE must use https"

for tool in curl jq node; do
  command -v "$tool" >/dev/null || die "$tool is required"
done

api="${WEBFUSE_API_BASE%/}/api/spaces/$WEBFUSE_SPACE_ID"

# The key goes to curl through a file descriptor, so it is not in the process list.
auth_header() {
  printf 'Authorization: Token %s\n' "$WEBFUSE_SPACE_KEY"
}

# api_call METHOD URL [curl args...]: prints the response body, fails on a non-2xx status.
api_call() {
  local method="$1" url="$2" body status
  shift 2
  body="$(mktemp)"
  status="$(curl --silent --show-error --output "$body" --write-out '%{http_code}' \
    --request "$method" --header @<(auth_header) "$@" "$url")" || {
    rm -f "$body"
    die "$method $url failed"
  }
  if [[ "$status" != 2* ]]; then
    echo "deploy: $method $url returned $status" >&2
    head -c 500 "$body" >&2
    echo >&2
    rm -f "$body"
    exit 1
  fi
  cat "$body"
  rm -f "$body"
}

# The list endpoints may return a plain array or a page with "results".
items='if type == "array" then . else .results end'

echo "deploy: building $zip_path" >&2
(cd "$ext_dir" && node scripts/build.ts >/dev/null)

if [[ "$dry_run" == "1" ]]; then
  echo "DRY_RUN GET $api/storages/ (Authorization: Token ***)"
  if [[ -n "$extension_id" ]]; then
    echo "DRY_RUN PUT $api/extensions/$extension_id/ multipart zip_file=@$zip_path storage_app=<storage id>"
  else
    echo "DRY_RUN GET $api/extensions/ (look for name \"$extension_name\")"
    echo "DRY_RUN POST $api/extensions/ multipart zip_file=@$zip_path storage_app=<storage id>"
    echo "DRY_RUN or PUT $api/extensions/<found id>/ with the same fields"
  fi
  exit 0
fi

storages="$(api_call GET "$api/storages/")"
storage_count="$(jq "$items | length" <<<"$storages")"
[[ "$storage_count" == "1" ]] || die "expected exactly one storage app, found $storage_count"
storage_id="$(jq -r "$items | .[0].id" <<<"$storages")"

if [[ -z "$extension_id" ]]; then
  extensions="$(api_call GET "$api/extensions/")"
  matches="$(jq -r --arg name "$extension_name" "[$items | .[] | select(.name == \$name) | .id]" <<<"$extensions")"
  match_count="$(jq 'length' <<<"$matches")"
  [[ "$match_count" -le 1 ]] || die "found $match_count extensions named $extension_name, set WEBFUSE_EXTENSION_ID"
  extension_id="$(jq -r '.[0] // empty' <<<"$matches")"
fi

form=(--form "zip_file=@$zip_path;type=application/zip" --form-string "storage_app=$storage_id")
if [[ -z "$extension_id" ]]; then
  created="$(api_call POST "$api/extensions/" "${form[@]}")"
  extension_id="$(jq -r '.id // empty' <<<"$created")"
  [[ -n "$extension_id" ]] || die "the create response has no id"
  echo "deploy: created extension $extension_id. Store it as WEBFUSE_EXTENSION_ID." >&2
else
  api_call PUT "$api/extensions/$extension_id/" "${form[@]}" >/dev/null
  echo "deploy: updated extension $extension_id" >&2
fi
echo "WEBFUSE_EXTENSION_ID=$extension_id"
