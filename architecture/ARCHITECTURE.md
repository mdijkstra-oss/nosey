# Architecture

This file holds decisions that apply to more than one part of the monorepo. Decisions for one part only live in that part's file: `BACKEND.md`, `EXTENSION.md`.

Real-time session activity analyzer for Webfuse sessions. It has two parts:

1. A Webfuse extension that runs inside each session.
2. A self-hosted web application outside the session.

## Platform context

- Webfuse is a rewriting web proxy. A Space is a configuration with a persistent URL. Opening the Space starts a Session.
- Webfuse injects the extensions installed in a Space into every session of that Space. End users install nothing.
- The backend must send CORS headers and must be reachable over public HTTPS.

## Stack

| Part | Technology |
|---|---|
| Backend | Go |
| Frontend (dashboard) | Vue 3, TypeScript |
| Extension | TypeScript, Manifest V3 |
| Database | PostgreSQL (Scaleway Managed Database) |
| Hosting | Scaleway |
| Infrastructure as code | OpenTofu with the `scaleway/scaleway` provider |

## Repository

One monorepo:

```
/backend              Go module
/web                  Vue dashboard
/extension            MV3 extension
/packages/contract    shared JSON fixtures for the wire format
/infra                OpenTofu
```

`web`, `extension` and `packages/*` form a pnpm workspace. The backend is a separate Go module.

## Code structure

### Vertical slices

Each app is split into feature slices. Tooling in CI enforces the slice boundaries.

- Backend: one package per feature under `internal/`. See `BACKEND.md`.
- Web and extension: `src/features/<slice>/` per feature, and `src/shared/` for UI primitives and the API client. A feature does not import another feature.

The Go compiler refuses import cycles. The import rules are written once per language, in the linter config. That config is the only place the rules are written.

| Part | Rules file | Check |
|---|---|---|
| Backend | `backend/.go-arch-lint.yml` | `go-arch-lint check` |
| Web, extension | dependency-cruiser config per app | `depcruise` |

### Elm-style components (Vue)

Each frontend slice follows the Model–Update–View pattern:

- `model.ts`: the state type of the slice.
- `msg.ts`: a discriminated union of the messages the slice accepts.
- `update.ts`: a pure function `(model, msg) => [model, effects]`.
- One composable per slice holds the model and exposes `dispatch(msg)`. Side effects (network, timers) run only in the composable.
- View components receive props and emit messages. They hold no business state.

Vue reactivity is mutable. Types and lint rules enforce this pattern, not the framework.

## Events

The extension captures activity in the page (see `EXTENSION.md`).

### Events sent to the backend

The extension sends two key event types to the backend:

1. A form was completed or submitted.
2. A sensitive URL was visited (for example `/checkout`, `/billing`, `/settings`).

Session lifecycle (session started, session ended) comes from Webfuse webhooks, not from the extension.

## Security

- The extension code is public. It holds no secrets.
- The backend binds each event to a verified session, not to a user.
- The backend validates every ingest request at runtime, because any client can call the ingest endpoint.
- The Webfuse Space API key and the webhook signing secret stay on the server.

## Configuration and secrets

Values are split by kind and stored in one place each. OpenTofu creates the stores and distributes the values.

### Naming

- `UPPER_SNAKE_CASE`.
- The prefix names the system the value belongs to: `WEBFUSE_`, `SCW_`, `DATABASE_`, `BACKEND_`.
- The same name is used in every place the value appears (GitHub, Scaleway, `.env`, OpenTofu variable `lower_snake_case` of the same words).

### Values

| Name | Kind | Used by | Source |
|---|---|---|---|
| `WEBFUSE_SPACE_ID` | variable | CI (extension deploy) | Webfuse Studio |
| `WEBFUSE_EXTENSION_ID` | variable | CI (extension deploy) | Webfuse Studio |
| `WEBFUSE_SPACE_KEY` | secret | backend (REST message), CI (extension deploy) | Webfuse Space settings → API |
| `WEBFUSE_WEBHOOK_SECRET` | secret | backend (webhook signature check) | Webfuse Space settings → API |
| `BACKEND_PUBLIC_URL` | variable | extension build (`env` and `host_permissions`), CORS config | OpenTofu output |
| `DATABASE_URL` | secret | backend | OpenTofu (managed database user) |
| `SCW_ACCESS_KEY`, `SCW_SECRET_KEY` | secret | CI (OpenTofu, image push) | Scaleway IAM |
| `SCW_PROJECT_ID`, `SCW_DEFAULT_REGION` | variable | CI (OpenTofu) | Scaleway |

### Where values live

| Place | Holds |
|---|---|
| GitHub Environment (`production`; one per environment) | CI variables and CI secrets |
| Scaleway Secret Manager | backend runtime secrets |
| `.env` per app (gitignored), `.env.example` committed | local development values |
| OpenTofu state | everything OpenTofu manages, so the state is a secret |

- The repository holds no secret values. `.env.example` and `*.tfvars.example` hold names only.
- Variables (not secret) go in GitHub variables. Secrets go in GitHub secrets. The two are never mixed.
- A new environment is a new GitHub Environment and a new Webfuse Space with the same names. Code does not change.

### OpenTofu

- The `integrations/github` provider manages the GitHub Environments, their variables (`github_actions_environment_variable`) and their secrets (`github_actions_environment_secret`).
- The `scaleway/scaleway` provider manages Secret Manager entries (`scaleway_secret`, `scaleway_secret_version`) and the database users.
- Values that only Webfuse can create (`WEBFUSE_SPACE_KEY`, `WEBFUSE_WEBHOOK_SECRET`, the ids) enter OpenTofu once as input variables, from a gitignored `*.tfvars` file or `TF_VAR_*`.
- State lives in a remote backend (Scaleway Object Storage) with OpenTofu state encryption enabled.
- Webfuse has no OpenTofu provider. Webfuse objects (webhooks, extension upload) are managed through the Webfuse REST API.

## Audit log

The audit log is append-only.

- The application writes to it through an insert-only API.
- Database permissions enforce this:
  - The application role has `INSERT` and `SELECT` on the audit table only. It has no `UPDATE`, `DELETE` or `TRUNCATE`.
  - The application role does not own the table. In PostgreSQL, the owner keeps all privileges whatever the grants say. A separate migration role owns the schema.
  - `PUBLIC` has no privileges on the table.
- `scaleway_rdb_privilege` sets privileges per database only. Table-level grants are therefore set in SQL.
- The design uses no hash chain and no Merkle tree.

## Testing

Every test body has three sections, marked with comments, in this order:

```
// 📦 Given <description>
<setup code, no assertions>

// ⚡ When <description>
<the action under test, no assertions>

// ✅ Then <description>
<assertions only>
```

- Each marker has a description on the same line and at least one statement under it.
- No code comes before `📦 Given`.

| | Go | TypeScript (Vitest) |
|---|---|---|
| Assertion | `t.Error*`, `t.Fatal*`, or `if … { t.Fatal…(…) }` | `expect(…)` statement |
| Errors and rejections | The When section stores the returned `err`. The Then section checks it. | `expect(…).toThrow()` or `await expect(…).rejects` under Then |
| Table-driven tests | The markers go in the `t.Run` closure. The check applies to the innermost function that has markers. | The markers go in the `it` / `test` callback. |
| Check | custom `go/analysis` analyzer (`go/ast` and the comment map) | custom ESLint rule |

Each check has its own tests.

## Wire contract between Go and TypeScript

Types are written by hand on each side. Shared JSON fixtures keep the two sides in sync. No code generator is used.

### Boundaries

| Boundary | Producer | Consumer |
|---|---|---|
| Ingest API | extension | backend |
| Dashboard API | backend | web |

Two kinds of types stay outside the shared contract:

- Webfuse webhook payloads. Webfuse owns that schema. The types live in the backend webhook slice.
- Messages inside the extension (content script, side panel, background). Both ends are in the extension package.

### Fixtures

```
packages/contract/fixtures/
  valid/<boundary>.<variant>.json
  invalid/<boundary>.<case>.json
```

- Each boundary has at least one valid and one invalid fixture per variant.

### Go side

- Structs with `json` and `validate` tags live in the slice that uses them.
- A table test per slice reads the fixtures for its boundaries:
  - Valid fixtures: unmarshal, validate, marshal again, and compare with the fixture.
  - Invalid fixtures: decoding or validation fails.
- The decoder uses `DisallowUnknownFields`.

### TypeScript side

- Zod schemas live in the feature slice that uses them.
- Event variants use `z.discriminatedUnion("kind", [...])`.
- Objects use `z.strictObject`, so unknown fields fail.
- A Vitest test per slice applies the same valid, invalid and round-trip checks as Go.

### Rules

- A change to the wire format starts with a change to the fixtures.
- CI runs the Go and TypeScript test suites on every change. A failure in either blocks the merge.
