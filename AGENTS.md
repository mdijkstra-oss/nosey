# AGENTS.md

Architecture and decisions live in `architecture/`:

- `architecture/ARCHITECTURE.md` holds decisions that apply to more than one part of the monorepo (backend, web, extension, contract, infra).
- A decision that applies to one part only goes in that part's file: `architecture/BACKEND.md`, `architecture/WEB.md`, `architecture/EXTENSION.md`, `architecture/INFRA.md`.
- When a decision in `ARCHITECTURE.md` turns out to concern one part only, move it to that part's file. Do not keep a copy in both.

## Webfuse

- Read the Webfuse developer docs (https://dev.webfu.se) before you write or change a statement about Webfuse behaviour, in code or in docs. Cite the page. 📝
- When the docs do not state a behaviour, write that it is not documented. Do not fill the gap with a guess. 📝

## Enforcement tiers

| Tier | Holds | Tools here |
|---|---|---|
| 🔒 Compiler | Types, import cycles, `internal/` visibility | Go compiler, `tsc` |
| 🧹 Lint | Import rules per folder | `go-arch-lint`, `dependency-cruiser` |
| 🧪 Test | Behaviour, wire contract | `go test`, Vitest |
| 🚪 Gate | Runs 🧹 and 🧪 for every change | CI |
| 📝 Prose | Nothing checks it | this file, `architecture/` |

- An enforced rule ends with its tier emoji and check name.
- A rule moves to ✅ only after it was seen failing once (add the bad import or payload, watch the check fail, remove it).
- When a check starts to hold a rule, move the rule to ✅ in the same change.
- The rules files (`.go-arch-lint.yml`, dependency-cruiser config) are the only source of the import rules. Do not restate them in another config.

## Backend structure

**✅ Enforced**
- No import cycles between packages. 🔒 `go build`

**⚠️ Not enforced**
- A slice imports `platform` only. Target: 🧹 `go-arch-lint check`
- Slices do not import each other. Target: 🧹 `go-arch-lint check`
- `platform` imports no slice. Target: 🧹 `go-arch-lint check`
- Only `cmd/` imports slices. Target: 🧹 `go-arch-lint check`
- A slice that needs another slice declares an interface. `cmd/server` injects the implementation. 📝
- `GET /v1/events`, `/v1/events/stream` and `/v1/events/facets` parse their filters into one shared Go struct. Target: 🔒 `go build`
- Queries page with a keyset cursor, never `OFFSET`. Target: 🧹 custom `go/analysis` analyzer `nooffset`
- The webhook handler rejects a bad HMAC signature and ignores a repeated `sequence_id`. Target: 🧪 unit tests with a fake store

## Frontend structure (web, extension)

**⚠️ Not enforced**
- A feature does not import another feature. Target: 🧹 `depcruise`
- `shared/` imports no feature. Target: 🧹 `depcruise`
- `update.ts` is pure: no network, timers or Vue imports. Target: 🧹 `depcruise`
- Side effects run only in the slice composable. 📝
- View components hold no business state. 📝

## Tests

**⚠️ Not enforced**
- Every Go test has `// 📦 Given …`, `// ⚡ When …`, `// ✅ Then …` in that order, each with a description and code under it. No assertion before Then, only assertions after it. In table-driven tests, the innermost function with markers is checked. Target: 🧹 custom `go/analysis` analyzer `givenwhenthen`
- Every Vitest test follows the same rule, with `expect(…)` as the assertion. Target: 🧹 custom ESLint rule `given-when-then`
- Each custom check (`givenwhenthen`, `nooffset`, `given-when-then`) has its own tests. Target: 🧪 `go test ./tools/...`, 🧪 Vitest for the ESLint rule

## Wire contract

**✅ Enforced**
- Fixtures are named `valid/<boundary>.<variant>.json` and `invalid/<boundary>.<variant>.<case>.json`. Each variant has at least one valid and one invalid fixture. 🧪 `pnpm --filter @nosey/contract test`

**⚠️ Not enforced**
- Go accepts every valid fixture, rejects every invalid fixture, and round-trips valid fixtures unchanged. Target: 🧪 `go test ./...` (`contract_test.go` per slice)
- TypeScript applies the same three checks. Target: 🧪 `pnpm -r test`
- Unknown fields fail on both sides (`DisallowUnknownFields`, `z.strictObject`). Target: 🧪 invalid fixtures with an extra field
- Both test suites block the merge. Target: 🚪 CI
- A wire format change starts with a fixture change. 📝
- TypeScript wire types come from the Zod schemas (`z.infer`), not from separate type declarations. Target: 🔒 `tsc`
- The `kind` values in the SQL `CHECK` match the Go `kind` constants. Target: 🧪 Go test that reads the migration file

## Audit log

**⚠️ Not enforced**
- The app role cannot `UPDATE`, `DELETE` or `TRUNCATE` the audit table. Target: 🧪 integration test against the local Postgres (`docker compose`) that runs the migration, then runs each statement as the app role and expects a permission error
- The app role does not own the audit table. Target: 🧪 same integration test, checks `pg_tables.tableowner`

## Security

**⚠️ Not enforced**
- The repository and the extension build hold no secret values. Target: 🚪 `gitleaks` on the repository and on `extension/build/`
- The backend validates every ingest request at runtime. Target: 🧪 invalid ingest fixtures against the HTTP handler
- Ingest sends the CORS headers from `BACKEND_CORS_ORIGIN`, and answers the preflight without auth. Target: 🧪 HTTP handler test
- A stored URL has no query values and no fragment. Target: 🧪 ingest unit test
- Dashboard routes return `401` without valid basic auth. Ingest and webhook routes do not ask for it. Target: 🧪 HTTP handler test

## Configuration

**⚠️ Not enforced**
- Every config name the code reads is in that app's `.env.example`. Target: 🚪 CI script
- In the generated `manifest.json`, the `env` entry `backendUrl` and the `host_permissions` pattern have the same origin. Target: 🧪 Vitest on the manifest generator

## Docs

**⚠️ Not enforced**
- Every link and file path in the Markdown files resolves. Target: 🚪 Markdown link check
