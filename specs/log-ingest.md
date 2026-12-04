# Spec: events through the Webfuse audit log

Status: to build. Branch `refactor/frameworks`, on top of `7c86c6e`.

## Goal

The extension stops calling the backend. It writes each key event to the Webfuse audit log with `browser.webfuseSession.log()`. Webfuse sends each entry to the backend as a signed `space.session.client_log_added` webhook, and retries it for up to 7 days. The backend stores the event with the Webfuse server time.

Reason: the extension queue lives in `storage.session`, which Webfuse clears at the session end (https://dev.webfu.se/extension-api/). So a backend outage at the session end lost events, and the queue, retries and clock logic could not fix that. Webfuse keeps the delivery on its servers instead.

## Webfuse facts

Docs:
- `log(entry: object)` writes a plain JSON object to the session audit log as `client_log`. Keys `var0` to `var9` are reserved and must hold strings (https://dev.webfu.se/session-api/).
- The Audit Log App must be on. `client_log_added` "is triggered when a client log is added to the audit logs of a session" (https://dev.webfu.se/webhooks/, https://dev.webfu.se/audit-log-app/).
- Every webhook is retried after a non-2xx answer: immediately, then 5, 10, 15 and 30 minutes, 1, 4, 8 and 12 hours, then every 24 hours for up to 7 days. After 300 failed requests Webfuse disables the webhook (https://dev.webfu.se/webhooks/).

Observed on 2026-12-04 (sessions `s20WbdNqNuqbRDCscRHQlZI7A` and `s20l7AH6COgPSTCRgUuVSMOnrA`, background script):
- The `client_log_added` body is `{sequence_id, created_at, category, data}`. `data` is our entry with `space_id` added. It has no session id and no entry time.
- `created_at` was about 1.3 s after the `log()` call, for each of 3 calls. The webhook reached the receiver about 0.1 s later.
- The webhook carries the `Webhook-Signature` header, like the session webhooks.

Not documented, assumed:
- `created_at` stays the same when Webfuse retries a delivery.
- A nested object in the entry (for example `form`) reaches `data` unchanged. Only flat entries were observed. Verify this in the real-session check (Done, item 6).
- The docs do not say if retries keep the order of the deliveries.

## Target state

### Extension

- The background calls `browser.webfuseSession.log(entry)` for each key event. It does not call the backend.
- `entry` is the key event (`KeyEvent` from `@nosey/api`) plus `session_id` from `getSessionInfo()`.
- When `log()` throws, the background logs a warning and drops the event. It does not retry.
- Removed: the forward queue, `storage.session` copy, retries, the backend client, `X-Sent-At`, the manifest `env` entry `backendUrl` and `host_permissions`. The build no longer needs `BACKEND_PUBLIC_URL`.
- Capture, classify, navigation and the overlay do not change.

### Backend

- The webhook slice handles `space.session.client_log_added`. Only our extension calls `log()` in this Space, so every entry is ours.
- The entry goes through the same rules as today's ingest body: the event union, strict fields (only `session_id` and `space_id` are extra), URL checks, redaction, path pattern and sensitive flag. An entry that breaks a rule gets 200 and a warning (signed, so a retry cannot fix it).
- `occurred_at` is `created_at`. `received_at` is the backend clock. The event `at` stays in `payload` as the participant clock, for information only.
- A repeated `(session_id, id)` is stored once (existing unique key).
- The session must exist and must have started at most 24 hours ago. An ended session still takes events, because a retry can arrive after the end.
- Unknown session: a retry of the `started` webhook can arrive after the entries. So answer 503 while `created_at` is less than 1 hour old, so Webfuse retries. After that, answer 200 and log a warning.
- The event rules move out of the HTTP handler. The webhook slice declares a small interface for "store one event", and `cmd/server` injects the implementation (`AGENTS.md`, Backend structure).
- Removed: `POST` and `OPTIONS /v1/events`, CORS, both rate limiters (tollbooth), `X-Session-Id`, `X-Sent-At`, `ClientIPHeader`, `wiretime.UnmarshalText` if nothing else uses it, `BACKEND_CORS_ORIGIN`.
- The OpenAPI document keeps the event types that the dashboard and the extension use. `openapi.json` and `openapi.d.ts` are generated again.

### Gateway

- The ingest route goes. The webhook route stays without login.
- `X-Nosey-Client-IP` goes, unless another route still needs it.

### Webfuse setup

- `make webhook` makes sure the webhook has the categories `space.session.started`, `space.session.ended` and `space.session.client_log_added`. It updates an existing webhook. Today it stops when the webhook exists.
- A make target makes sure the Audit Log App is on, with the storage app. It is on in production since 2026-12-04 (app id 10774), added by hand.

### Docs and rules

- `ARCHITECTURE.md`, `BACKEND.md`, `EXTENSION.md`, `GATEWAY.md`, `INFRA.md` and `README.md` describe the new path, with the facts and assumptions above. Remove what describes ingest, the forwarder, CORS, rate limits and event time.
- `AGENTS.md`: remove or rewrite every rule about ingest, CORS, the per-IP limit, the client IP header and the manifest origin. Each new enforced rule names its check and was seen failing once.
- Today's webhook rule stays: a signed delivery that cannot be used gets 200. The unknown-session 503 is the one exception, and the docs say why.

## Order

1. Backend takes `client_log_added` next to today's ingest. Deploy it.
2. `make webhook` adds the category.
3. The extension switches to `log()`. Deploy it.
4. Remove ingest from the backend and the gateway, and the old extension code. Deploy.

Each step is its own commit, and the gate passes for each.

## Done

1. `CHECK_ALL=1 scripts/check.sh` passes.
2. Go tests, each seen failing once, show that the webhook handler:
   - stores a signed `client_log_added` entry with `occurred_at = created_at`
   - stores a repeat once
   - answers 200 and stores nothing for an entry that breaks a rule, and redacts URLs as today
   - answers 503 for an unknown session while `created_at` is under 1 hour old, and 200 after that
   - stores an event for an ended session
3. An extension test shows that the background calls `log()` with `session_id` and the key event, and does not call `fetch`.
4. No code, config or doc refers to `/v1/events` POST, CORS, tollbooth, `X-Sent-At`, `X-Session-Id` or the forwarder (`rg` finds nothing).
5. The gateway test script passes without the ingest route.
6. A real session on the Space (`make` target or script) shows a navigation and a form submit in the dashboard within a few seconds, with `form` intact. Then the session ends, and the replay plays both in order.

## Out of scope

- The `space.session.audit_logs_created` webhook (the full log at the end). The individual webhooks are enough.
- Web dashboard changes. It reads `audit_events` as today.
