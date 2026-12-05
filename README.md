# nosey

Real-time activity analyzer for Webfuse sessions.

- Dashboard: https://nosey.mdijkstra.dev (basic auth)
- API: https://nosey-api.mdijkstra.dev (the Webfuse webhook. The dashboard API needs basic auth)
- Webfuse space: https://surfly.online/+nosey/ (members only)

## What it does

- A Webfuse extension runs inside each session. It captures activity in the page and shows it live in the extension popup: the last event and a count for each kind.
- The extension sends every navigation and every form submit to the backend, through the Webfuse audit log. It also finds navigations in single-page apps.
- Only the origin and the path of an address leave the page, with `:id` for each id-like segment (`/user/:id`). The backend groups events by host and path pattern and marks sensitive paths (for example `/checkout`, `/billing`, `/settings`).
- A Go backend stores these events in an append-only audit log in PostgreSQL. It learns about session start and end from signed Webfuse webhooks.
- A Caddy gateway is the only public entry. It asks for the dashboard login and forwards to the backend and the dashboard, which have no public endpoint.
- A Vue dashboard lists sessions and their events, live. After a session ends, or 24 hours after its start when no end arrived, it replays the events in their original order and pace, with play, pause, speed and a timeline you can drag.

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

1. `make hooks`: secret scan before a commit, the checks before a push.
2. Backend and database: [`backend/README.md`](backend/README.md).
3. Dashboard: [`web/README.md`](web/README.md).
4. The whole stack behind the gateway, as in production: [`gateway/README.md`](gateway/README.md) (Local stack).

All checks: `make check`.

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

- A tag `v*` deploys all four parts (`backend`, `web`, `gateway`, `extension`) with GitHub Actions, after it ran every check (`.github/workflows/deploy.yml`): `git tag v1.0.0`, then `git push origin v1.0.0`. A push without a tag deploys nothing.
- After a change to a Go wire type: `make api`, then commit `backend/openapi.json` and `packages/api/openapi.d.ts`.
- Infrastructure changes: `cd infra && make plan && make apply`.
- The dashboard login: the user is `nosey`. For the password, run `make -C infra get KEY=basic_auth_password`. OpenTofu made it, and only the state holds it.
- The extension upload does not reload running sessions. Start a new session to get the new version.

## Decisions to discuss

- **The audit log is append-only for every request, but the backend container holds the owner password.** The backend runs the schema migration at start as the table owner, then serves all requests as an app role that has no `DELETE` and no `UPDATE` on audit rows. An attacker who takes control of the container could use the owner password to delete audit rows. Production fix: a separate migration job that alone holds that password. Details: `architecture/INFRA.md` (Database migrations).
- **Key events go through the Webfuse audit log.** The extension writes each event with `log()`, and Webfuse sends it to the backend as a signed webhook. Webfuse retries a failed delivery for up to 7 days, so a shorter backend outage loses no event of a session that the backend knows. An entry for a session that the backend does not know is retried for 1 hour, then dropped. The extension calls no backend and holds no queue. Each event has two times: the Webfuse server time of the log entry is the time in the lists, and the browser time gives the order and the pace of the replay (`architecture/BACKEND.md`, Events from the audit log).
- **The backend cannot check who wrote an entry.** It stores an entry only for a session it learned about from a signed webhook, until 24 hours after its start. A participant can still forge events for each such session, not only for their own.
- **Only origin and path are stored.** The log is append-only, so a stored token could never be deleted. The query string and the fragment do not leave the page, and an id-like path segment becomes `:id`. Known limit: a token of letters only in the path stays (`architecture/ARCHITECTURE.md`, Security).
- **Navigation in single-page apps.** `history.pushState` fires no event of its own. The content script uses the Navigation API where the browser has it, and checks the URL every 500 ms where not. It sends a `navigation` only when the URL without its fragment changed (`architecture/EXTENSION.md`, Navigation).
- **Webhook signature encoding.** The Webfuse docs do not state if the signature is hex or base64, or if it covers the gzipped body. Every real delivery up to 2026-12-04 matched hex HMAC-SHA256 over the gunzipped body, so the backend accepts only that (`architecture/BACKEND.md`, Signature check).
- **The capture trusts only the browser.** A page script can dispatch a `click` or a `submit` of its own. The capture ignores each event with `isTrusted` false, so the log holds user actions only (`architecture/EXTENSION.md`, Capture).
- **"Form submitted" means that the browser fired a `submit` event.** A submit that the page cancels still counts. A form that is sent without that event, or a form in a shadow root or an iframe, is not seen (`architecture/EXTENSION.md`, Capture).

## Documentation

- [`SYSTEM.md`](SYSTEM.md): charts of the system. The path of one event, the inside of each part, the database, production and the deploy. Start here for an overview.
- `architecture/`: the decisions and their reasons. `ARCHITECTURE.md` holds those that span parts. `BACKEND.md`, `WEB.md`, `GATEWAY.md`, `EXTENSION.md` and `INFRA.md` hold one part each.
- The `README.md` of each part: how to set it up, run it and deploy it.
- `AGENTS.md`: rules for contributors and agents, and how each rule is enforced.
- Webfuse developer documentation: https://dev.webfu.se
