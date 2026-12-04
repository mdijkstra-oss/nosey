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

Needs Docker, Go, Node (version in `.node-version`), pnpm and gitleaks.

1. `make hooks`: secret scan before a commit, the CI checks before a push.
2. Backend and database: [`backend/README.md`](backend/README.md).
3. Dashboard: [`web/README.md`](web/README.md).
4. The whole stack behind the gateway, as in production: [`gateway/README.md`](gateway/README.md) (Local stack).

All CI checks: `make check`.

## Deploy

The first deploy is in [`infra/README.md`](infra/README.md) (First deploy order). It needs these values from Webfuse:

| Name | Source |
|---|---|
| `WEBFUSE_API_BASE` | `https://surfly.online` |
| `WEBFUSE_SPACE_ID` | Webfuse Studio |
| `WEBFUSE_EXTENSION_ID` | Webfuse Studio |
| `WEBFUSE_SPACE_KEY` | Webfuse Space settings → API |
| `WEBFUSE_WEBHOOK_SECRET` | Webfuse Space settings → API |

After that:

- A push to `main` deploys the part that changed (`backend`, `web`, `gateway`, `extension`) with GitHub Actions.
- After a change to a Go wire type: `make api`, then commit `backend/openapi.json` and `packages/api/openapi.d.ts`.
- Infrastructure changes: `cd infra && make plan && make apply`.
- The extension upload does not reload running sessions. Start a new session to get the new version.

## Decisions to discuss

- **The audit log is append-only for every request, but the backend container holds the owner password.** The backend runs the schema migration at start as the table owner, then serves all requests as an app role that has no `DELETE` and no `UPDATE` on audit rows. An attacker who takes control of the container could use the owner password to delete audit rows. Production fix: a separate migration job that alone holds that password. Details: `architecture/INFRA.md` (Database migrations).
- **The session id is the ingest credential.** The backend accepts events only for a session it learned about from a signed webhook, until 24 hours after its start. An ended session still takes the events the extension queued before the end. The participant knows the id, so a participant can forge events for their own session. The id is also part of the session URL, so it can be in the browser history and in shared links.
- **CORS is not the control.** Ingest started with `Access-Control-Allow-Origin: *`, because the Webfuse docs do not state the exact extension origin. The backend logs the origin it sees. A real session showed `https://extensions.surfly.online`, and production now allows only that origin. A client outside a browser ignores CORS anyway.
- **Query values are removed before storage.** The log is append-only, so a token in a query string could never be deleted. The stored URL keeps only the query keys.
- **Navigation in single-page apps.** `history.pushState` fires no event. The content script checks the URL on `popstate` and every 500 ms while the page is visible. It sends a `navigation` only when the URL without its fragment changed.
- **Webhook signature encoding.** The Webfuse docs do not state if the signature is hex or base64, or if it covers the gzipped body. Every real delivery up to 2026-12-04 matched hex HMAC-SHA256 over the gunzipped body, so the backend accepts only that (`architecture/BACKEND.md`, Signature check).
- **Forms sent by script are not captured.** A form that a script sends without a `submit` event is not seen as `form_submitted`.

## Documentation

- `architecture/`: the decisions and their reasons. `ARCHITECTURE.md` holds those that span parts. `BACKEND.md`, `WEB.md`, `GATEWAY.md`, `EXTENSION.md` and `INFRA.md` hold one part each.
- The `README.md` of each part: how to set it up, run it and deploy it.
- `AGENTS.md`: rules for contributors and agents, and how each rule is enforced.
- Webfuse developer documentation: https://dev.webfu.se
