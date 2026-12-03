# AGENTS.md

Architecture and decisions live in `architecture/`:

- `architecture/ARCHITECTURE.md` holds decisions that apply to more than one part of the monorepo (backend, web, extension, contract, infra).
- A decision that applies to one part only goes in that part's file: `architecture/BACKEND.md`, `architecture/EXTENSION.md`, and `architecture/WEB.md` when the web part gets its own decisions.
- When a decision in `ARCHITECTURE.md` turns out to concern one part only, move it to that part's file. Do not keep a copy in both.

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
- Each check has its own tests. Target: 🧪 `go test ./tools/...`, 🧪 Vitest for the ESLint rule

## Wire contract

**⚠️ Not enforced**
- Go accepts every valid fixture, rejects every invalid fixture, and round-trips valid fixtures unchanged. Target: 🧪 `go test ./...` (`contract_test.go` per slice)
- TypeScript applies the same three checks. Target: 🧪 `pnpm -r test`
- Unknown fields fail on both sides (`DisallowUnknownFields`, `z.strictObject`). Target: 🧪 invalid fixtures with an extra field
- Both test suites block the merge. Target: 🚪 CI
- A wire format change starts with a fixture change. 📝

## Audit log

**⚠️ Not enforced**
- The app role cannot `UPDATE`, `DELETE` or `TRUNCATE` the audit table. Target: 🧪 integration test that runs each statement as the app role and expects a permission error
- The app role does not own the audit table. Target: 🧪 same integration test, checks `pg_tables.tableowner`

## Security

**⚠️ Not enforced**
- The extension holds no secrets. 📝
- The backend validates every ingest request at runtime. Target: 🧪 invalid ingest fixtures against the HTTP handler
