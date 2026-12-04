#!/usr/bin/env bash
# Uploads the built dashboard (web/dist) to the web bucket. The same script runs locally and in CI
# (architecture/INFRA.md, CI/CD). Build first: pnpm --filter web build
#
# Env:   WEB_BUCKET                               required, the bucket name (OpenTofu output web_bucket)
#        AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY a Scaleway API key that may write the bucket
#        SCW_DEFAULT_REGION                       default nl-ams
set -euo pipefail

dist="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/web/dist"
bucket="${WEB_BUCKET:?WEB_BUCKET is required, for example nosey-mdijkstra-web}"
region="${SCW_DEFAULT_REGION:-nl-ams}"

export AWS_DEFAULT_REGION="$region"
export AWS_ENDPOINT_URL_S3="https://s3.$region.scw.cloud"

# index.html goes last, so it never names an asset that is not there yet. Old assets stay: a tab that
# still runs the previous build can load them.
aws s3 sync "$dist/assets" "s3://$bucket/assets"
aws s3 cp "$dist/index.html" "s3://$bucket/index.html"
echo "Uploaded web/dist to $bucket."
