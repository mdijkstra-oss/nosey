# Architecture

This file holds decisions that apply to more than one part of the monorepo. Decisions for one part only live in that part's file: `BACKEND.md`, `WEB.md`, `GATEWAY.md`, `EXTENSION.md`, `INFRA.md`.

Real-time session activity analyzer for Webfuse sessions. It has two parts:

1. A Webfuse extension that runs inside each session.
2. A self-hosted web application outside the session.

## Platform context

- Webfuse is a rewriting web proxy. A Space is a configuration with a persistent URL. Opening the Space starts a Session.
- Webfuse injects the extensions installed in a Space into every session of that Space. End users install nothing.
- The backend must send CORS headers. Its ingest and webhook routes must be reachable over public HTTPS. The gateway makes them reachable (`GATEWAY.md`).

## Stack

| Part | Technology |
|---|---|
| Backend | Go |
| Frontend (dashboard) | Vue 3, TypeScript |
| Extension | TypeScript, Manifest V3 |
| Database | PostgreSQL (Scaleway Managed Database) |
| Hosting | Scaleway Serverless Containers (gateway, backend), Scaleway Object Storage website (web) |
| Gateway container | Caddy (the only public entry: domains, routes, dashboard login) |
| Infrastructure as code | OpenTofu with the `scaleway/scaleway` provider |

## Repository

One monorepo:

```
/backend              Go module
/web                  Vue dashboard
/extension            MV3 extension
/gateway              Caddy gateway
/scripts              deploy-container.sh (backend, gateway), deploy-web.sh
/packages/api         TypeScript types generated from backend/openapi.json
/packages/eslint-rules custom ESLint rule given-when-then
/infra                OpenTofu
```

`web`, `extension` and `packages/*` form a pnpm workspace. The backend is a separate Go module. Toolchains: the latest stable Go (pinned in `go.mod`), the current Node LTS, pnpm pinned with `packageManager`.

## Code structure

### Vertical slices

Each app is split into feature slices. Tooling in CI enforces the slice boundaries.

- Backend: one package per feature under `internal/`. See `BACKEND.md`.
- Web and extension: `src/features/<slice>/` per feature, and `src/shared/` for UI primitives and the API client. A feature does not import another feature.
- Each app has one composition root that may import features: `web/src/app/`, `extension/src/content.ts` and `extension/src/background.ts`. A feature does not import a composition root.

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

1. `form_submitted`: a form was submitted.
2. `navigation`: the page URL changed. Every navigation is sent, also the ones a single-page app makes with `history.pushState`. A URL change detector finds them (see `EXTENSION.md`).

The backend marks a navigation as sensitive when its path matches a configured list (for example `/checkout`, `/billing`, `/settings`). This flag is the "sensitive URL visited" event from the brief.

The body of each event is defined in `BACKEND.md` (Ingest body).

Session lifecycle (session started, session ended) comes from Webfuse webhooks, not from the extension.

## Security

- The extension code is public. It holds no secrets.
- The backend binds each event to a verified session, not to a user.
- The backend validates every ingest request at runtime, because any client can call the ingest endpoint.
- The webhook signing secret stays on the server. The Webfuse Space API key stays in CI (extension deploy) and in `infra/.env`. The backend does not hold it.
- CORS is not the security control for ingest. The session id is (see `BACKEND.md`, Session authentication).
- The backend redacts query values and fragments from URLs before it stores them, because the audit log is append-only.
- The gateway is the only entry that people and callers use. The backend has no public endpoint. The web bucket website endpoint is public, but holds only the built files (`WEB.md`, Hosting).
- The dashboard and the dashboard API need basic auth. The gateway checks it (see `GATEWAY.md`). Ingest and the webhook do not need it, because they have their own checks.

## Hosting

The gateway and the backend run as Scaleway Serverless Containers. The built dashboard is in a Scaleway Object Storage bucket with website hosting. Both domains, `nosey-api.mdijkstra.dev` and `nosey.mdijkstra.dev`, point to the gateway. The gateway forwards to the private endpoint of the backend and, after the login, to the website endpoint of the bucket. The extension is a zip uploaded to the Webfuse Space. Details, CI/CD and OpenTofu are in `INFRA.md`.

```mermaid
flowchart LR
    X[Extension] -->|POST /v1/events| G
    F[Webfuse] -->|POST /webhooks/webfuse| G
    U[Browser] -->|basic auth| G
    G[Gateway, public] -->|ingest, webhook, GET /v1/*| B[Backend, private]
    G -->|other paths| W[Web bucket]
    B --> D[(PostgreSQL, private)]
```

## Configuration and secrets

Values are split by kind and stored in one place each. OpenTofu creates the stores and distributes the values.

### Naming

- `UPPER_SNAKE_CASE`.
- The prefix names the system the value belongs to: `WEBFUSE_`, `SCW_`, `DATABASE_`, `BACKEND_`, `WEB_`, `GATEWAY_`. `PORT` is the one exception.
- The same name is used in every place the value appears (GitHub, Scaleway, `.env`, OpenTofu variable `lower_snake_case` of the same words).

### Values

| Name | Kind | Used by | Source |
|---|---|---|---|
| `WEBFUSE_API_BASE` | variable | CI (extension deploy), `make webhook` | `https://surfly.online` |
| `WEBFUSE_SPACE_ID` | variable | CI (extension deploy), `make webhook` | Webfuse Studio |
| `WEBFUSE_EXTENSION_ID` | variable | CI (extension deploy) | Webfuse Studio |
| `WEBFUSE_SPACE_KEY` | secret | CI (extension deploy), `make webhook` | Webfuse Space settings → API |
| `WEBFUSE_WEBHOOK_SECRET` | secret | backend (webhook signature check) | Webfuse Space settings → API |
| `BACKEND_PUBLIC_URL` | variable | extension build (`env` and `host_permissions`), `make webhook` | OpenTofu output (the gateway host `nosey-api`) |
| `WEB_DEV_BACKEND_URL` | variable | web dev server (Vite `/v1` proxy), local only | `web/.env` |
| `BACKEND_PRIVATE_URL` | variable | gateway (Caddy upstream) | OpenTofu (backend private endpoint) |
| `WEB_BUCKET_URL` | variable | gateway (Caddy upstream) | OpenTofu (web bucket website endpoint) |
| `WEB_BUCKET` | variable | CI (dashboard upload) | OpenTofu (web bucket name) |
| `BACKEND_CORS_ORIGIN` | variable | backend (ingest CORS) | `*` first, then the logged extension origin |
| `BACKEND_SENSITIVE_PATHS` | variable | backend (sensitive flag) | OpenTofu variable |
| `GATEWAY_BASIC_AUTH_USER` | variable | gateway (dashboard login) | OpenTofu (fixed value `nosey`) |
| `GATEWAY_BASIC_AUTH_HASH` | secret | gateway (dashboard login) | OpenTofu (`random_password` `bcrypt_hash`). The plain password is an OpenTofu output only |
| `DATABASE_URL` | secret | backend (app role, all requests) | OpenTofu (managed database user) |
| `DATABASE_OWNER_URL` | secret | backend (migration at start only) | OpenTofu (managed database user) |
| `SCW_ACCESS_KEY`, `SCW_SECRET_KEY` | secret | CI (image push, container deploy, dashboard upload) | OpenTofu (`nosey-ci` IAM key) |
| `SCW_DEFAULT_PROJECT_ID`, `SCW_DEFAULT_ORGANIZATION_ID`, `SCW_DEFAULT_REGION` | variable | CI (container deploy, dashboard upload) | OpenTofu |
| `SCW_REGISTRY_ENDPOINT`, `SCW_BACKEND_CONTAINER_ID`, `SCW_GATEWAY_CONTAINER_ID` | variable | CI (image push, container deploy) | OpenTofu |
| `PORT` | variable | backend and gateway containers | container setting (8080). The one name without a system prefix, because it is the container convention |

### Where values live

| Place | Holds |
|---|---|
| GitHub Environment (`production`; one per environment) | CI variables and CI secrets |
| Container secret environment variables (set by OpenTofu) | backend and gateway runtime secrets |
| `.env` per app (gitignored), `.env.example` committed | local development values |
| OpenTofu state | everything OpenTofu manages, so the state is a secret |

- The repository holds no secret values. `.env.example` holds names only. `infra/terraform.tfvars` is committed and holds only values that are not secret. OpenTofu reads its secrets from `infra/.env` (gitignored) as `TF_VAR_*` (`INFRA.md`).
- Variables (not secret) go in GitHub variables. Secrets go in GitHub secrets. The two are never mixed.
- A new environment is a new GitHub Environment and a new Webfuse Space with the same names. Code does not change.

## Audit log

The audit log is append-only.

- The application writes to it through an insert-only API.
- Database permissions enforce this:
  - The application role has `INSERT` and `SELECT` on `audit_events` and `webhook_deliveries`, and `UPDATE` only on `sessions.ended_at`. It has no `DELETE` or `TRUNCATE` on any table. The exact grants are in `BACKEND.md` (Database schema).
  - The application role does not own the table. In PostgreSQL, the owner keeps all privileges whatever the grants say. A separate migration role owns the schema.
  - `PUBLIC` has no privileges on the table.
- `scaleway_rdb_privilege` sets privileges per database only. Table-level grants are therefore set in SQL, by the migration at every start (see `INFRA.md`, Database privileges).
- The design uses no hash chain and no Merkle tree.
- The backend runs the migration at start as the owner role, so the backend container holds the owner password. See `INFRA.md` (Database migrations) for this trade-off.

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

The Go types are the one source of the wire format. Huma builds the OpenAPI document from them. openapi-typescript generates the TypeScript types from that document.

```
Go types ──Huma──▶ backend/openapi.json ──openapi-typescript──▶ packages/api/openapi.d.ts
```

### Boundaries

| Boundary | Producer | Consumer |
|---|---|---|
| Ingest API | extension | backend |
| Dashboard API | backend | web |

Two kinds of types stay outside the generated types:

- Webfuse webhook payloads. Webfuse owns that schema. The types live in the backend webhook slice.
- Messages inside the extension (content script, background). Both ends are in the extension package.

### Go side

- Request and response structs live in the slice that uses them. Tags hold the field rules (`enum`, `format`, `maxLength`, `nullable`). `Resolve` holds the rules that span fields.
- Huma refuses unknown fields (`additionalProperties: false`, the Huma default).
- Go is the only runtime check of the wire format. It is the trust boundary. Handler tests send a bad body for each rule and expect a refusal (`internal/ingest/handler_test.go`).
- `make -C backend openapi` writes `backend/openapi.json`. It needs no database and no network. `go test ./cmd/server` fails when the committed file differs from the routes.

### TypeScript side

- `@nosey/api` (`packages/api`) holds the generated `openapi.d.ts` and `index.ts`, which gives the types short names (`Session`, `AuditEvent`, `KeyEvent`).
- The package holds types only. No code from it goes into a bundle.
- SSE: the spec lists each message as `{ event, data }`. `StreamData<'audit_event'>` is the data type of one event name.
- TypeScript does not parse the responses of the backend, or the bodies that it sends.

### Rules

- A change to the wire format starts with a change to a Go type. `make api` at the root then writes the spec and the types. Commit both.
- `web.yml` generates the types again and fails on a difference (`git diff --exit-code`).
- CI runs the Go and TypeScript test suites on each pull request and on each push to `main` that touches the app. The deploy job of each app needs its `check` job, so a failure stops the deploy. No branch protection is configured, so a failure does not block a merge.
