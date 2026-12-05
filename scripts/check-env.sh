#!/usr/bin/env bash
# Every config name that the code of an app reads is in that app's .env.example
# (AGENTS.md, Configuration). A name in a comment line counts: an optional
# setting has no value there. infra is not checked: its names are OpenTofu
# variables, and tofu validate holds those.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

fail=0
# check APP: reads the names on stdin, one or more per line.
check() {
  local app="$1" name bad=0
  while read -r name; do
    grep -qE "^(# ?)?${name}=" "$app/.env.example" && continue
    echo "check-env: $app reads $name, but $app/.env.example does not have it" >&2
    bad=1
  done < <(grep -oE '[A-Z][A-Z0-9_]+$' | sort -u)
  return "$bad"
}
# A pattern with no match is not an error here.
found() { git grep -hoE "$@" || true; }
drop() { grep -vE "$1" || true; }

found '(env:"|os\.(Getenv|LookupEnv)\(")[A-Z][A-Z0-9_]+' -- 'backend/*.go' | check backend || fail=1
# Vite sets these itself.
found 'env\.[A-Z][A-Z0-9_]+' -- web/vite.config.ts 'web/src/*.ts' 'web/src/*.vue' |
  drop '\.(MODE|DEV|PROD|SSR|BASE_URL)$' | check web || fail=1
found '\{\$[A-Z][A-Z0-9_]+' -- gateway/Caddyfile | check gateway || fail=1
{
  found '\$\{?[A-Z][A-Z0-9_]+' -- 'extension/scripts/*.sh' | drop 'BASH_SOURCE$'
  found 'process\.env\.[A-Z][A-Z0-9_]+' -- 'extension/*.ts'
} | check extension || fail=1

exit "$fail"
