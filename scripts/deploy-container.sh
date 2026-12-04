#!/usr/bin/env bash
# Builds the image of one container part for linux/amd64, pushes it to the Scaleway registry and points the
# container at it. The same script runs locally and in CI (architecture/INFRA.md, CI/CD).
#
# Usage: scripts/deploy-container.sh <backend|gateway> [tag]   tag defaults to IMAGE_TAG, then to the short git SHA
# Env:   SCW_REGISTRY_ENDPOINT     required, for example rg.nl-ams.scw.cloud/nosey
#        SCW_<PART>_CONTAINER_ID   empty: push the image only and exit 0 (first deploy, before OpenTofu made the container)
#        SCW_DEFAULT_REGION        default nl-ams
#        DRY_RUN=1                 print the commands instead of running them
set -euo pipefail

part="${1:?usage: scripts/deploy-container.sh <backend|gateway> [tag]}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

case "$part" in
  backend | gateway) ;;
  *)
    echo "unknown part: $part (backend or gateway)" >&2
    exit 2
    ;;
esac

tag="${2:-${IMAGE_TAG:-$(git -C "$repo_root" rev-parse --short HEAD)}}"
region="${SCW_DEFAULT_REGION:-nl-ams}"
registry="${SCW_REGISTRY_ENDPOINT:?SCW_REGISTRY_ENDPOINT is required, for example rg.nl-ams.scw.cloud/nosey}"
image="${registry%/}/nosey-$part:${tag}"
container_var="SCW_$(tr '[:lower:]' '[:upper:]' <<<"$part")_CONTAINER_ID"
container_id="${!container_var:-}"
dry_run="${DRY_RUN:-0}"

run() {
  if [[ "$dry_run" == "1" ]]; then
    printf '+'
    printf ' %q' "$@"
    printf '\n'
  else
    "$@"
  fi
}

run scw registry login region="$region"
run docker buildx build --platform linux/amd64 --tag "$image" --push "$repo_root/$part"

if [[ -z "$container_id" ]]; then
  echo "$container_var is empty: pushed $image and updated no container."
  exit 0
fi

# Scaleway starts a new deployment only when the update changes the container, so an unchanged image needs a redeploy.
if [[ "$dry_run" == "1" ]]; then
  current="(read with: scw container container get $container_id region=$region -o json)"
else
  current="$(scw container container get "$container_id" region="$region" -o json | jq -r '.image // .registry_image // empty')"
fi

if [[ "$current" == "$image" ]]; then
  run scw container container redeploy "$container_id" region="$region" --wait
else
  run scw container container update "$container_id" image="$image" region="$region" --wait
fi
echo "Deployed $image to container $container_id."
