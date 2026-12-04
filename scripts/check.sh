#!/usr/bin/env bash
# The CI checks, run on this machine. .githooks/pre-push gives the changed
# files on stdin, and only the sections for those files run. CHECK_ALL=1
# (make check) runs every section. The checks read the working tree, not the
# pushed commits.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

all="${CHECK_ALL:-0}"
changed=""
if [ "$all" != 1 ]; then
  changed="$(cat)"
fi

touches() { [ "$all" = 1 ] || grep -qE "$1" <<<"$changed"; }
section() { printf '\n== %s\n' "$1"; }
need() {
  command -v "$1" >/dev/null || { echo "check: $1 is not installed. $2" >&2; exit 1; }
}

section "repo: secrets, links"
need gitleaks "go install github.com/zricethezav/gitleaks/v8@latest"
gitleaks git --redact --no-banner .
need lychee "brew install lychee"
# Tracked files only: a local checkout also has node_modules, which CI does not.
git ls-files -z '*.md' | xargs -0 lychee --offline --no-progress --include-fragments

if touches '^\.github/|\.sh$'; then
  section "repo: workflows, shell scripts"
  need actionlint "go install github.com/rhysd/actionlint/cmd/actionlint@latest"
  actionlint
  git ls-files -z '*.sh' | xargs -0 shellcheck
fi

if touches '^(backend|infra/local)/'; then
  section "backend"
  # Without a database the integration tests skip and pass, so a missing one fails here.
  nc -z localhost 55432 2>/dev/null || { echo "check: start Postgres first: make -C backend up" >&2; exit 1; }
  (
    cd backend
    export NOSEY_TEST_DATABASE_URL="postgres://nosey_owner:owner-local-pw@localhost:55432/nosey_test?sslmode=disable"
    export NOSEY_TEST_APP_DATABASE_URL="postgres://nosey_app:app-local-pw@localhost:55432/nosey_test?sslmode=disable"
    make vet lint
    go test -race ./...
  )
fi

if touches '^(web|packages)/|^backend/openapi\.json$|^pnpm-lock\.yaml$'; then
  section "web"
  pnpm --filter @nosey/api generate
  git diff --exit-code packages/api
  for task in typecheck lint test; do
    pnpm --filter "{./web}..." --filter "./packages/**" run --if-present "$task"
  done
  pnpm --filter "{./web}..." run --if-present build
fi

if touches '^(extension|packages)/|^backend/openapi\.json$|^pnpm-lock\.yaml$'; then
  section "extension"
  for task in typecheck lint test; do
    pnpm --filter "{./extension}..." --filter "./packages/**" run --if-present "$task"
  done
  BACKEND_PUBLIC_URL=https://nosey-api.mdijkstra.dev pnpm --filter "{./extension}..." run --if-present build
  gitleaks dir --redact --no-banner extension/build
fi

if touches '^gateway/'; then
  section "gateway"
  gateway/scripts/test.sh
fi

if touches '^infra/'; then
  section "infra"
  (
    cd infra
    tofu fmt -check -recursive -diff
    [ -d .terraform ] || tofu init -backend=false -input=false
    tofu validate
  )
fi

printf '\n== all checks passed\n'
