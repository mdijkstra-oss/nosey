#!/usr/bin/env bash
# Builds the backend image for linux/amd64, pushes it, and points the container
# at it (INFRA.md, CI/CD). The same script runs locally and in CI.
#
# Env: SCW_REGISTRY_ENDPOINT (required), SCW_DEFAULT_REGION (default nl-ams),
#      SCW_BACKEND_CONTAINER_ID (empty: push only), IMAGE_TAG (default: short git SHA),
#      DRY_RUN=1 prints the commands instead of running them.
set -euo pipefail

: "${SCW_REGISTRY_ENDPOINT:?set SCW_REGISTRY_ENDPOINT}"
SCW_DEFAULT_REGION="${SCW_DEFAULT_REGION:-nl-ams}"

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

IMAGE_TAG="${IMAGE_TAG:-$(git rev-parse --short HEAD)}"
image="$SCW_REGISTRY_ENDPOINT/nosey-backend:$IMAGE_TAG"

run() {
  if [[ ${DRY_RUN:-} == 1 ]]; then
    printf '+'
    printf ' %q' "$@"
    printf '\n'
  else
    "$@"
  fi
}

run scw registry login region="$SCW_DEFAULT_REGION"
run docker buildx build --platform linux/amd64 -t "$image" --push backend

if [[ -z ${SCW_BACKEND_CONTAINER_ID:-} ]]; then
  echo "SCW_BACKEND_CONTAINER_ID is empty: pushed $image, no container to update."
  exit 0
fi

# A new image reference starts a rollout; "redeploy" is only needed for a reused tag.
run scw container container update "$SCW_BACKEND_CONTAINER_ID" image="$image" region="$SCW_DEFAULT_REGION" --wait
