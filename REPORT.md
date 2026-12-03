# Overnight report

## Phase 0: setup

- Docs merged into `main` (fast-forward).
- `temp.md` values moved to `infra/.env` (gitignored, checked with `git check-ignore`). `temp.md` deleted.
- Webfuse facts checked with read-only API calls: Space 4933 is `solo`. The API host is `https://surfly.online`. Storage app 5476 ("Default Storage").
- Root scaffold: pnpm workspace (pnpm 12.16.1, Node 26), Go module (Go 1.26.11 toolchain), `.env.example` per app.
- `.githooks/pre-commit` runs gitleaks. Seen failing: a staged file with a fake AWS key and a private key was refused (2 leaks found), then removed.
- gitleaks over the full history: no leaks.

## Phase 1: contract

- `packages/contract/fixtures`: 6 valid variants (`ingest.navigation`, `ingest.form_submitted`, `dashboard.sessions_page`, `dashboard.events_page`, `dashboard.facets`, `dashboard.sse_session`) and 12 invalid cases.
- Layout test passes. Seen failing: a renamed fixture (`dashboard.Facets.json`) failed the name and pairing checks, then was restored.
- The invalid fixture name now includes the variant (`invalid/<boundary>.<variant>.<case>.json`), so the pairing can be checked. `ARCHITECTURE.md` updated.
- The fixture rule moved to ✅ in `AGENTS.md`.

## Phase 2: parallel tracks

### Track D: infra and CI (merged)

- OpenTofu for every resource in `INFRA.md`, `Makefile`, `scripts/webfuse-webhook.sh`, five workflows with actions pinned by SHA.
- Checks: `tofu fmt`, `tofu validate`, actionlint, shellcheck, lychee (offline) all clean. Each seen failing once. The webhook script was tested against a local mock server only.
- Variable validations tested with `tofu plan` in a scratch copy with no backend and no resources.
- Deviations:
  - `PORT` is set by Scaleway from the container port.
  - The database needs a first admin user. `nosey_admin` gets a write-only password.
  - The volume is `sbs_5k`, 5 GB.
  - GitHub refuses empty variables, so the container ids and the extension id are created once they have values.
- Registry namespace renamed to `nosey-mdijkstra`, because the name is global across Scaleway.

### Track C: extension (merged)

- Composition roots, capture, activity overlay, classify, URL change detector, forward queue, typed `browser` wrapper, Zod ingest schema, build and deploy scripts.
- Checks:
  - typecheck and lint pass (ESLint strict, depcruise, shellcheck).
  - 75 tests pass.
  - The build makes a zip with the manifest from `EXTENSION.md`.
  - `deploy.sh` was tested with `DRY_RUN=1` and with a fake `curl`.
  - Seen failing: depcruise (3 bad imports), the manifest test, the contract test.
- Deviations:
  - `zod/mini` keeps each bundle at about 30 KB, not 460 KB.
  - `ActivityEvent` has an optional `form` field, so classify stays a pure function.
  - The 500 ms poll sends only URLs that changed.
  - Statuses the docs do not name (403, 404) are dropped, not retried.
- Open: the Webfuse docs do not say if the URLs in the sandbox and in `tabs.onUpdated` are the original or the proxied URLs. Check this in the first real session.

### Track B: web and ESLint rule (merged)

- One-page Vue dashboard: sessions, facets, events (SSE), replay. Elm-style slices, `app/` composition root, Zod API schemas, Caddy container, deploy script.
- `@nosey/eslint-rules` with the `given-when-then` rule (17 tests).
- Checks:
  - typecheck, lint (ESLint and depcruise), 102 tests and the build pass.
  - The Docker image was built and run against a mock backend: health, SPA fallback, `Authorization` passed through, upstream `Host`, SSE not buffered.
  - Checked in Chrome through the container: live rows, facet toggles, replay at 8×, scrub, exit with filters restored.
  - Seen failing: `given-when-then` (in the rule package and in web), every depcruise rule, the purity lint and the contract test.
- Deviations:
  - The `scw` flags are `image=` and `container redeploy`. `INFRA.md` named flags that do not exist, so the doc is corrected.
  - New folder `shared/elm/` for the store and the `Update` type.
  - An ESLint purity rule bans timers, `fetch` and `Date.now` in `update.ts`.
  - TypeScript is 6.0, because typescript-eslint does not support 7.

### Track A: backend (merged)

- Route table, migration at start, LISTEN fan-out, webhook (signature variants, dedupe), ingest (strict decode, URL handling, limits), logs (keyset pages, facets, SSE hub), analyzers `givenwhenthen` and `nooffset`, `.go-arch-lint.yml`, Dockerfile (distroless, non-root), compose on port 55432, `fake-session.sh`, `deploy.sh`.
- On `main` with compose Postgres: `make vet lint` clean, `go test ./...` 181 pass, 0 skip.
- Seen failing: givenwhenthen, nooffset, go-arch-lint (3 bad imports), both contract tests, the audit grant test.
- Deviations:
  - Two test URLs (owner and app) against the `nosey_test` database.
  - Ingest requires `Content-Type: application/json` (415 otherwise).
  - The per-IP limit uses the last `X-Forwarded-For` entry.
  - Redaction also drops user info from URLs.
- Fixed on merge: the CI vet tool path (`noseyvet`), and the web deploy script now reads `IMAGE_TAG`.
- `AGENTS.md`: rules moved to ✅ where a check was seen failing. The audit owner rule and the check-tests rule stay ⚠️, because no one saw them fail.

## Phase 3: local integration

- Stack: compose Postgres, `nosey-backend:local` and `nosey-web:local` images on one Docker network. Web on port 8090 (8081 is used by another app here).
- `fake-session.sh` (live and ended): webhooks 200, events 201. The stored URLs have no query values and no fragment.
- Dashboard in Chrome:
  - Without login, `/v1/sessions` returns 401.
  - Live rows arrive through SSE, and facet counts update.
  - Replay plays to 10/10 with the highlight. Exit restores the filters.
  - The test browser cannot answer a login dialog, so a local Caddy proxy added the `Authorization` header. This is a test aid only.
- Extension: the built bundles ran in a page with a stub `browser` API, against the local backend. The CORS preflight returned 204. Navigation (sensitive `/checkout/payment`) and `form_submitted` (2 fields, no values, `action` redacted) were stored. The overlay drew.
- Change on request: hand-written `.env` loading, CORS and migration code are replaced with `joho/godotenv`, `rs/cors` and `pressly/goose` (subagent, see below).

### After merging B, C and D on `main`

- `pnpm install --frozen-lockfile` passes.
- `pnpm -r typecheck`, `lint` and `test` are green: contract 4, eslint-rules 17, web 102, extension 75.
- The extension and web builds pass.
