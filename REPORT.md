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

## Phase 4: review gate

Three read-only reviews: correctness, security, rules and docs. None found a blocker.

Fixed (two fix agents, see below):
- Correctness MAJOR: after a LISTEN reconnect, open streams kept running and missed rows. The hub now drops the streams, and the browsers reconnect.
- Correctness MAJOR: the stream resumed on the client clock (`occurred_at`), so late rows were lost. Now it resumes on a server sequence.
- Docs MAJOR: README step 5 failed, because `fake-session.sh` did not read `backend/.env`.
- Docs MAJOR: some rules had working checks but were still marked ⚠️. Each check is now seen failing once, then moved.
- Many MINOR items: backlog paging, hub read errors, a time limit on 401 retries in the extension, the `form.action` scheme, a 24 h session limit for ingest, key-only query tokens, Caddy security headers, a non-root web container, GET-only `/v1` proxy, stale docs, and a flaky stream test.

Gate result after the fixes: Go 211 tests (0 skip, run twice with `-race`), Vitest 201, typecheck, lint and builds clean. The local stack was rebuilt: goose applied 00002, the live stream works on the new sequence cursor, the CSP causes no console errors, and a POST through the web proxy returns 405. New fixture `invalid/ingest.form_submitted.bad_action_scheme.json`.

Not fixed, by decision:
- The backend holds the owner password, so code running in the app could change audit rows. This is the chosen trade-off ("migration at start"). It is listed in README "Decisions to discuss".
- CORS stays `*` until the real extension origin shows in the logs.
- The `production` environment has no required reviewer. It is a one-person repo.
- The CI key expires on 2026-12-18, as agreed.

Check on the live platform:
- Does Webfuse sign the body only, or `id.timestamp.body`?
- Is the webhook `session_id` the same value as `getSessionInfo().sessionId`?
- Does the Scaleway gateway append `X-Forwarded-For`?
- Does `nosey_owner` have `CREATE` on schema `public`?

### After merging B, C and D on `main`

- `pnpm install --frozen-lockfile` passes.
- `pnpm -r typecheck`, `lint` and `test` are green: contract 4, eslint-rules 17, web 102, extension 75.
- The extension and web builds pass.

## Phase 5: deploy

1. gitleaks: clean on all commits and on `extension/build/`. The repo is now public. The state bucket `nosey-tfstate` (nl-ams, private, versioned) is in the main project.
2. First apply with no containers: 29 resources. The database was ready after 4 min 34 s.
3. The first images (`b556081`, linux/amd64) were pushed with the deploy scripts.
4. Second apply with the image tags: containers, CNAME records (TTL 60), domains with TLS. 8 resources.
   - `/healthz` returns 200. The dashboard routes return 401 without login and 200 with it.
   - Fake sessions against production: webhooks 200, events stored, live SSE seen in Chrome.
5. `make webhook`: a webhook for `space.session.started` and `space.session.ended` is in space 4933.
6. Extension uploaded to Webfuse: id `2753`. The id is in `terraform.tfvars` and in GitHub.
7. Push to `main`: all workflows pass (`repo`, `infra`, `backend`, `web`, `extension`), including the three deploy jobs. Both containers run the CI image of `3552e39`.
   - Fix: the part workflows did not start on the first push of a new branch. They now also have `workflow_dispatch`.
8. Real Webfuse sessions, joined as "nosey-check" with an `example.com` address:
   - Session start and end webhooks pass the signature check. The sessions show as live, then as ended.
   - Bug found: the content script failed with "the browser extension API is not available". In the sandbox, `browser` is not a property of `globalThis`. Fixed by reading the bare `browser` and `chrome` names. After the fix, the overlay shows in the page.
   - Stored from a real session: `/checkout` and `/billing` as sensitive, with the original URLs and no query values. `form_submitted` on httpbin.org, with 12 fields and no values.
   - The real session replays on the production dashboard.
   - CORS: the extension calls come from `https://extensions.surfly.online`. `backend_cors_origin` is now that origin. Another origin gets no CORS header.
   - Found: one page load gave two `navigation` rows. `tabs.onUpdated` reported the page under the tab id before the first content message switched all sources to the single tab key. Fixed: the detector drops the same URL from another key within 2 s. Checked in a new real session (`s20z71oQ…`): one page load gave one row.
   - Webhook signature: all 12 production deliveries, including 6 real ones (`sequence_id` 3615–3620), matched the hex HMAC of the gunzipped body. `Verify` now accepts only that. Fixtures from the documented payloads are in `backend/internal/webhook/testdata/`.

Local DNS on this machine still had a negative answer for the new names. Tests used DNS-over-HTTPS (1.1.1.1). Public resolvers answer correctly.

## Phase 6: result

Live:
- Dashboard: https://nosey.mdijkstra.dev (user `nosey`, password: `cd infra && make get KEY=basic_auth_password`)
- API: https://nosey-api.mdijkstra.dev
- Webfuse space: https://surfly.online/+nosey/ (extension "nosey", id 2753)

Brief, checked:
- Extension captures `navigation` (sensitive `/checkout`, `/billing`, `/settings`) and `form_submitted`, in real time. Listeners are passive, and the overlay is in a closed shadow root.
- Live sessions list and key events: SSE, seen in production.
- Replay after the session ends: play, pause, speed, scrub, original order and pace. Seen locally.
- The audit log persists: Postgres, insert-only for the app role (tested).
- Vue and Go, README with run steps and decisions.

For you (the owner):
1. Done (2026-12-04): `TF_VAR_state_passphrase` is saved in the owner's password manager. A lost passphrase is a lost state.
2. The CI key expires on 2026-12-18, as agreed. After that date the deploy jobs fail and the live site keeps running. To deploy again, set a new `api_key_expires_at` in `infra/terraform.tfvars` and run `make apply`.
3. Production holds my test sessions (`fakeprod…` and three real `s20…` sessions). The audit log is append-only, so they stay. A new database is the only way to remove them.

Costs: one db-dev-s (about €10/month), two containers with min_scale 1, a registry, a private network.
