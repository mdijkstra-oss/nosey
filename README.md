# nosey

Real-time activity analyzer for Webfuse sessions.

- Dashboard: https://nosey.mdijkstra.dev (basic auth)
- API: https://nosey-api.mdijkstra.dev (ingest and webhook. The dashboard API needs basic auth)
- Webfuse space: https://surfly.online/+nosey/ (members only)

## What it does

- A Webfuse extension runs inside each session. It captures activity in the page and shows the last event in a small box on the page.
- The extension sends every navigation and every form submit to the backend. A URL check in the page also finds navigations in single-page apps.
- The backend groups URLs by host and path pattern (`/user/:id`) and marks sensitive paths (for example `/checkout`, `/billing`, `/settings`). It removes query values before it stores a URL.
- A Go backend stores these events in an append-only audit log in PostgreSQL. It learns about session start and end from signed Webfuse webhooks.
- A Caddy gateway is the only public entry. It asks for the dashboard login and forwards to the backend and the dashboard, which have no public endpoint.
- A Vue dashboard lists sessions and their events, live. After a session ends, it replays the events in their original order and pace, with play, pause, speed and a timeline you can drag.

## Repository

```
/backend              Go backend
/web                  Vue dashboard
/extension            Webfuse extension (Manifest V3)
/gateway              Caddy gateway, the only public entry
/packages/api         TypeScript types generated from backend/openapi.json
/packages/eslint-rules custom ESLint rule
/infra                OpenTofu (Scaleway, DNS, GitHub Environment)
```

## Run locally

Needs Docker, Go, Node (current LTS) and pnpm.

1. `cp backend/.env.example backend/.env`, `cp web/.env.example web/.env`.
2. `make -C backend up` (PostgreSQL 17 with the two roles, from `infra/local/compose.yaml`).
3. `make -C backend dev` (live reload; runs the migration, listens on `:8080`).
4. `pnpm install && pnpm --filter web dev`, then open the URL Vite prints. The dev server asks for no login.
5. `backend/scripts/fake-session.sh` sends a signed session-start webhook and a few events, so you see data without Webfuse.

The whole stack with the gateway in front, as in production: `docker compose -f infra/local/compose.yaml --profile stack up -d --build`, then open http://localhost:8380 (user `nosey`, password `local-dashboard-pw`) and run `BASE_URL=http://localhost:8380 backend/scripts/fake-session.sh`. Only the gateway has a host port.

Tests: `cd backend && go test ./...` and `pnpm -r test`. The backend integration tests need the local Postgres (`make -C backend up`) and the variables `NOSEY_TEST_DATABASE_URL` (owner role) and `NOSEY_TEST_APP_DATABASE_URL` (app role) from `backend/.env.example`. Without them they skip.

## Deploy

The first deploy is in `architecture/INFRA.md` (First deploy order). After that:

- A push to `main` deploys the part that changed (`backend`, `web`, `gateway`, `extension`) with GitHub Actions.
- Infrastructure changes: `cd infra && make plan && make apply`.
- The extension upload does not reload running sessions. Start a new session to get the new version.

## Decisions to discuss

- **The audit log is append-only for every request, but the backend container holds the owner password.** The backend runs the schema migration at start as the table owner, then serves all requests as an app role that has no `DELETE` and no `UPDATE` on audit rows. An attacker who takes control of the container could use the owner password to delete audit rows. Production fix: a separate migration job that alone holds that password. Details: `architecture/INFRA.md` (Database migrations).
- **The session id is the ingest credential.** The backend accepts events only for a session it learned about from a signed webhook and that has not ended. The participant knows the id, so a participant can forge events for their own session. The id is also part of the session URL, so it can be in the browser history and in shared links.
- **CORS is not the control.** Ingest started with `Access-Control-Allow-Origin: *`, because the Webfuse docs do not state the exact extension origin. The backend logs the origin it sees. A real session showed `https://extensions.surfly.online`, and production now allows only that origin. A client outside a browser ignores CORS anyway.
- **Query values are removed before storage.** The log is append-only, so a token in a query string could never be deleted. The stored URL keeps only the query keys.
- **Navigation in single-page apps.** `history.pushState` fires no event. The content script checks the URL on `popstate`, `hashchange` and every 500 ms while the page is visible. It sends a `navigation` only when the URL without its fragment changed.
- **Webhook signature encoding.** The Webfuse docs do not state if the signature is hex or base64, or if it covers the gzipped body. The first version accepts each of these variants (each a full HMAC with the secret) and logs which one matched. The real delivery then becomes a test fixture.
- **Forms sent by script are not captured.** A form that a script sends without a `submit` event is not seen as `form_submitted`.

## Documentation

- `architecture/ARCHITECTURE.md`: decisions that apply to more than one part.
- `architecture/BACKEND.md`: endpoints, API shapes, session authentication, database schema, URL handling, live updates.
- `architecture/WEB.md`: dashboard layout, replay, container.
- `architecture/GATEWAY.md`: routes, dashboard login, client address, security headers.
- `architecture/EXTENSION.md`: capture, navigation, forward, overlay, build and deploy.
- `architecture/INFRA.md`: Scaleway resources, domains, OpenTofu, CI/CD, first deploy order.
- `AGENTS.md`: rules for contributors and agents, and how each rule is enforced.
- Webfuse developer documentation: https://dev.webfu.se
