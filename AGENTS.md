# AGENTS.md

Architecture and decisions live in `architecture/`. Use the `architecture-docs` skill to write or trim them.

- `architecture/` holds decisions only: reasons the code cannot show, external facts with a source, rules that span parts, accepted risks.
- A part's `README.md` holds how to set it up and run it. A step that a script can do is a `make` target, not prose.

Where a decision goes:

- `architecture/ARCHITECTURE.md` holds decisions that apply to more than one part of the monorepo (backend, web, gateway, extension, API types, infra).
- A decision that applies to one part only goes in that part's file: `architecture/BACKEND.md`, `architecture/WEB.md`, `architecture/GATEWAY.md`, `architecture/EXTENSION.md`, `architecture/INFRA.md`.
- When a decision in `ARCHITECTURE.md` turns out to concern one part only, move it to that part's file. Do not keep a copy in both.

## Webfuse

- Read the Webfuse developer docs (https://dev.webfu.se) before you write or change a statement about Webfuse behaviour, in code or in docs. Cite the page. 📝
- When the docs do not state a behaviour, write that it is not documented. Do not fill the gap with a guess. 📝

## What goes in this file

- A rule that holds for a whole part or for the whole repository: all imports, all tests, all wire types, all config names. Each one is a choice that a contributor can make differently in two places when nothing states it.
- The behaviour of one function or one route does not go here. Its test holds it, and its reason is in `architecture/`.

## Enforcement tiers

| Tier | Holds | Tools here |
|---|---|---|
| 🔒 Compiler | Types, import cycles, `internal/` visibility | Go compiler, `tsc` |
| 🧹 Lint | Import rules per folder | `go-arch-lint`, `dependency-cruiser` |
| 🧪 Test | Behaviour, wire contract | `go test`, Vitest |
| 🚪 Gate | Runs 🧹 and 🧪 for every change | pre-push hook (`scripts/check.sh`), tag pipeline (`.github/workflows/deploy.yml`) |
| 📝 Prose | Nothing checks it | this file, `architecture/` |

- One person works on this repository. Do not add pull requests, branch protection, required CI checks or a workflow that runs on a push. The pre-push hook is the gate: it blocks a push when a check fails, and it runs the checks for the changed files only. `git push --no-verify` skips the hook.
- A tag `v*` starts the one workflow, `deploy.yml`. It runs every check one time, then deploys the four parts. So a push that skipped the hook cannot reach production unchecked (`architecture/ARCHITECTURE.md`, Checks and deploy).
- An enforced rule ends with its tier emoji and check name.
- A rule moves to ✅ only after it was seen failing once (add the bad import or payload, watch the check fail, remove it).
- When a check starts to hold a rule, move the rule to ✅ in the same change.
- The rules files (`.go-arch-lint.yml`, dependency-cruiser config) are the only source of the import rules. Do not restate them in another config.

## Backend structure

**✅ Enforced**
- No import cycles between packages. 🔒 `go build`
- Imports between slices, shared packages and `cmd/` follow `backend/.go-arch-lint.yml`. That file is the only list of these rules. 🧹 `go-arch-lint check`
- Methods follow their type: constructors first, then exported methods, then unexported ones. So `Register` follows `New` in every handler. 🧹 `golangci-lint run` (`funcorder`)
- `GET /v1/events`, `/v1/events/stream` and `/v1/events/facets` take the same filters, from one shared Go struct (`EventFilter`). The test compares the filters of the three routes in `backend/openapi.json`. 🧪 `go test ./cmd/server` (`TestEveryEventRouteTakesTheSameFilters`)

**⚠️ Not enforced**
- A slice splits its files by role: `handler.go` for what it gives to Huma, `store.go` for all its SQL, one file per concept for the rest. A slice with no SQL and no rules is one file (`architecture/BACKEND.md`, Layout). 📝
- A slice that needs another slice declares an interface. `cmd/server` injects the implementation. 📝

## Frontend structure (web, extension)

**✅ Enforced**
- A feature does not import another feature. 🧹 `depcruise`
- `shared/` imports no feature. 🧹 `depcruise`
- `update.ts` is pure: no network, timers or Vue imports. 🧹 `depcruise` (`update-is-pure`), ESLint `no-restricted-globals` (web)
- Only `*.test.ts` files import `src/testing/` (web). 🧹 `depcruise` (`testing-only-in-tests`)

**⚠️ Not enforced**
- A slice uses an Elm-style store only when its state has real transitions. Otherwise it is a plain composable (`architecture/WEB.md`, Slice state). 📝
- Side effects run only in the slice composable. 📝

## Tests

**✅ Enforced**
- Every Go and Vitest test has `📦 Given …`, `⚡ When …`, `✅ Then …` comments in that order. Each marker has a description. When and Then have code under them. Code under Given is optional. No code comes before Given. In table-driven tests, the innermost function with markers is checked. 🧹 `make vet` (`givenwhenthen`), ESLint `@nosey/given-when-then`
- Go: before Then, `t.Fatal` and `t.Fatalf` can stop the test on a setup error. Other `testing.TB` assertions (`t.Error*`, `t.Fail*`) come only after Then. After Then, only assertions come: a `t.Error*` or `t.Fatal*` call, or an `if`, `for` or block that holds only assertions. 🧹 `make vet` (`givenwhenthen`)
- Vitest: `expect(…)` comes only after Then. `assert(…)` can narrow a type in any section. After Then, only `expect(…)` and `assert(…)` statements come. 🧹 ESLint `@nosey/given-when-then`
- Each custom check has its own tests. 🧪 `go test ./analyzers/...`, Vitest in `packages/eslint-rules`

**⚠️ Not enforced**
- A behaviour has its test at one level only. Do not test the same behaviour again in a slice test, a store test and a `cmd/server` test. 📝

## Wire contract

**✅ Enforced**
- `backend/openapi.json` is the OpenAPI document that Huma builds from the Go types. The committed file matches the routes. 🧪 `go test ./cmd/server` (`TestOpenAPIDocumentIsCommitted`)
- `packages/api/openapi.d.ts` is generated from `backend/openapi.json` and matches it. 🚪 `scripts/check.sh` (web) and `deploy.yml` (`check-web`): `pnpm --filter @nosey/api generate`, then `git diff --exit-code`
- The SQL `CHECK` on `audit_events.kind` and every `kind` filter in `backend/openapi.json` list exactly the Go kinds (`event.Kinds`). 🧪 `go test ./cmd/server` (`TestEveryKindEnumMatchesTheDatabaseCheck`)
- A wire format change starts with a change to a Go type. A hand edit of `backend/openapi.json` or `packages/api/openapi.d.ts` fails the two checks above. 🧪 `TestOpenAPIDocumentIsCommitted`, 🚪 `scripts/check.sh` (web), `deploy.yml` (`check-web`)
- In web, only `src/shared/api/` calls the backend: no `fetch`, `XMLHttpRequest`, `EventSource`, `WebSocket`, `ky` or `openapi-fetch` elsewhere. 🧹 ESLint (`web/eslint.config.ts`)
- The extension calls no backend. Its manifest has no `host_permissions` and no `env`, and the background writes each key event with `log()`, without `fetch`. 🧪 Vitest (`record.test.ts`, `manifest.test.ts`)

## Audit log

**✅ Enforced**
- The app role cannot `UPDATE`, `DELETE` or `TRUNCATE` the audit table. 🧪 `go test ./internal/migrations` (`TestAppRoleCannotChangeTheAuditLog`), against the local Postgres (`infra/local/compose.yaml`)
- The app role does not own the audit table. 🧪 `go test ./internal/migrations` (`TestAppRoleOwnsNoTable`)

## Security

**✅ Enforced**
- The repository and the extension build hold no secret values. 🚪 `gitleaks` on the repository and on `extension/build/`, in `scripts/check.sh` and in `deploy.yml` (`check-secrets`, `check-extension`), and the pre-commit hook
- The backend validates every client log entry at runtime. 🧪 `go test ./internal/events` (`TestRecordRefusesEntriesThatBreakARule`, `TestRecordReportsAnUnknownSession`)
- A rule that the extension and the backend both implement has one shared case file, and both test against it. Today: the URL cut to origin and path, in `packages/api/url-cases.json`. 🧪 `go test ./internal/events` (`TestRedact`), Vitest (`extension/src/shared/url.test.ts`)

## Gateway

**✅ Enforced**
- The login is in the gateway only. Every route needs basic auth, except `/healthz` and the webhook path. The backend has no login code. 🧪 `gateway/scripts/test.sh`
- The backend gets no `Authorization` header. 🧪 `gateway/scripts/test.sh`

## Configuration

**✅ Enforced**
- Every config name that the code of `backend`, `web`, `gateway` or `extension` reads is in that app's `.env.example`. `infra` is not in this check: its names are OpenTofu variables, and `tofu validate` holds those. 🚪 `scripts/check-env.sh`, in `scripts/check.sh` and in `deploy.yml` (`check-workflows`)

## Local development

**⚠️ Not enforced**
- A dev server always runs with live reload, so it never serves stale code: backend `make dev` (air), web `pnpm --filter web dev` (Vite). Do not run `go run` or a built image as the dev server. 📝

## Docs

**✅ Enforced**
- Every link and file path in the Markdown files resolves. 🚪 lychee in `scripts/check.sh` and in `deploy.yml` (`check-links`)
