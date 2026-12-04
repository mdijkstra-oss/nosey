# Architecture

This file holds decisions that apply to more than one part of the monorepo. A decision for one part lives in that part's file: `BACKEND.md`, `WEB.md`, `GATEWAY.md`, `EXTENSION.md`, `INFRA.md`.

## Platform context

- Webfuse injects the extensions installed in a Space into every session of that Space. End users install nothing.
- The extension writes key events to the Webfuse audit log, and Webfuse sends them and the session changes as webhooks (`BACKEND.md`, Events from the audit log). So the webhook must be on public HTTPS. The gateway gives it the public entry (`GATEWAY.md`).

## Code structure

The slice rules are in `../AGENTS.md` and in the linter configs (`backend/.go-arch-lint.yml`, `.dependency-cruiser.cjs` per app).

## Events

The brief asks for key events. The extension sends two kinds: `form_submitted` and `navigation`. A navigation includes the URL changes a single-page app makes with `history.pushState` (`EXTENSION.md`, Navigation).

- The backend, not the extension, marks a navigation as sensitive when its path matches a prefix in `BACKEND_SENSITIVE_PATHS`. This flag is the "sensitive URL visited" event from the brief.
- Session start and end come from Webfuse webhooks, not from the extension.

## Security

- The extension code is public. It holds no secrets.
- The backend binds each event to a session that a signed webhook created, not to a user (`BACKEND.md`, Events from the audit log).
- The webhook signing secret stays on the server. The Webfuse Space API key stays in CI (extension deploy) and in `infra/.env`. No backend flow calls the Webfuse REST API, so the backend does not hold it.
- The backend removes query values and fragments from URLs before it stores them, because the audit log is append-only.
- The gateway is the only entry. The backend has no public endpoint. The web bucket website endpoint is public, but holds only the built files (`WEB.md`, Hosting).
- The gateway asks for basic auth on the dashboard and the dashboard API (`GATEWAY.md`). The webhook has its own check, the signature, so it does not need it.

## Configuration and secrets

Each value is stored in one place. OpenTofu creates the stores and distributes the values.

- Names are `UPPER_SNAKE_CASE`. The prefix names the system the value belongs to: `WEBFUSE_`, `SCW_`, `DATABASE_`, `BACKEND_`, `WEB_`, `GATEWAY_`. `PORT` is the one exception, because it is the container convention.
- A value has the same name in every place (GitHub, Scaleway, `.env`). The OpenTofu variable is the same words in `lower_snake_case`.
- CI values live in the GitHub Environment (`production`). Variables go in GitHub variables, secrets in GitHub secrets.
- Runtime secrets of the backend and gateway live in container secret environment variables, set by OpenTofu.
- Local values live in a gitignored `.env` per app. The committed `.env.example` holds names only. `infra/terraform.tfvars` holds only values that are not secret (`INFRA.md`, Values).
- The OpenTofu state holds everything OpenTofu manages, so the state is a secret.
- A new environment is a new GitHub Environment and a new Webfuse Space with the same names. Code does not change.

## Audit log

The audit log is append-only. Database permissions enforce this:

- The app role can only `SELECT` and `INSERT`, plus `UPDATE` on the session columns that an end sets. It has no `DELETE` or `TRUNCATE`. `PUBLIC` has no privileges. The exact grants are in `BACKEND.md` (Database schema).
- The app role does not own the tables, because in PostgreSQL the owner keeps all privileges whatever the grants say. A separate owner role runs the migration.
- `scaleway_rdb_privilege` sets privileges per database only. So the table grants are SQL, run by the migration at every start (`INFRA.md`, Database privileges).
- The backend container holds the owner password, so the append-only rule does not hold against a compromised backend (`INFRA.md`, Database migrations).

## Testing

The test layout rule and its checks are in `../AGENTS.md` (Tests).

- A setup guard (`t.Fatal`, `assert(…)`) stops the test when setup or I/O fails. It does not check the behaviour under test, so it can go in any section.
- An error under test is stored in When and checked in Then. In Vitest, use `expect(…).toThrow()` or `await expect(…).rejects` under Then.

## Wire contract between Go and TypeScript

The Go types are the one source of the wire format. Huma builds `backend/openapi.json` from them. openapi-typescript generates `packages/api/openapi.d.ts` from that document.

- Two boundaries use the generated types: the key event (extension to backend, through the Webfuse audit log) and the dashboard API (backend to web). The key event is in the document as the `client_log_entry` webhook, because Huma leaves out a schema that nothing refers to.
- The Webfuse webhook envelope stays outside, because Webfuse owns that schema. Their types live in the backend webhook slice. Messages inside the extension stay outside too, because both ends are in one package.
- Times are RFC 3339, UTC, with milliseconds (`backend/internal/wiretime`).
- `@nosey/api` holds types only. No code from it goes into a bundle.
- Each app's deploy job needs its `check` job, so a failed test stops the deploy. One person works on this repository, so there are no pull requests and no branch protection. The pre-push hook (`scripts/check.sh`) stops a push when a check fails (`AGENTS.md`, Enforcement tiers).
