# Backend architecture

Go module in `/backend`. Cross-part decisions (stack, wire contract, audit log, testing) are in `ARCHITECTURE.md`. Setup is in [`backend/README.md`](../backend/README.md).

## Layout

- One package per feature (slice) under `internal/`. A slice has a `Register(huma.API)` method. `cmd/server` calls it.
- Every slice uses the same file roles. `handler.go` holds the HTTP side only: `Register`, the Huma operations, input and output structs, middleware, and the map from slice errors to status codes. `store.go` holds the SQL only: the `Store` interface and `pgStore`. Each other file holds the rules of one concept and has its name (`url.go`, `signature.go`, `cursor.go`).
- A slice that needs a capability from another slice declares a small interface. `cmd/server` injects the implementation.
- Tests replace a store through the `export_test.go` file of the slice (`NewWithStore`), so the seam is not in the production build.
- A handler returns an unexpected error as it is. `hideServerErrors` (`cmd/server/router.go`) logs it and sends a bare `500`, so no database message reaches the client.
- On `SIGTERM` the server waits up to 10 seconds for open requests. Request contexts do not end at shutdown, so an ingest or webhook write in flight commits. Open SSE streams end when the shutdown starts. 🧪 `TestShutdownLetsAnInFlightWriteFinish`, `TestStreamEndsAtShutdown`

## Endpoints

| Method and path | Caller | Check |
|---|---|---|
| `GET /healthz` | Scaleway health check | none |
| `POST /webhooks/webfuse` | Webfuse | HMAC signature in `webhook-signature` |
| `OPTIONS /v1/events` | browser preflight | none |
| `POST /v1/events` | extension background | session id in `X-Session-Id` |
| `GET /v1/sessions`, `GET /v1/events`, `/v1/events/facets`, `/v1/events/stream` | dashboard | basic auth in the gateway |

The backend checks no login. The gateway asks for basic auth on the dashboard routes (`GATEWAY.md`).

## Webhooks

Source: https://dev.webfu.se/webhooks/

- The envelope holds `category`, `created_at`, `data` and `sequence_id`.
- The webhook subscribes to `space.session.started`, `space.session.ended` and `space.session.client_log_added` (`INFRA.md`, Webfuse setup). The handler answers `200` to any other category, so Webfuse does not retry it.
- Webfuse owns this schema. The decoder ignores unknown fields here, unlike the wire contract.
- Webfuse counts a delivery as failed when no `2xx` arrives within 5 seconds. It retries immediately, then after 5, 10, 15 and 30 minutes, 1, 4, 8 and 12 hours, then every 24 hours for up to 7 days. After 300 failed requests it disables the webhook and emails the admins. So the handler only verifies, stores and returns.
- The docs do not say if a `4xx` is retried differently from a `5xx`, or if the 300 failures count per delivery or in total. So a signed delivery that the handler cannot use (not JSON, a missing or bad field) gets `200` and a warning in the log. A retry of the same body cannot succeed, and each failure moves the webhook closer to the limit.
- A bad signature still gets `401`. When the secret is wrong, Webfuse keeps retrying for 7 days, so a fixed secret still receives those deliveries. A `200` would lose them.
- Fields used: `data.session_id` (string), `data.space_id` (number in the example, stored as text), `data.started_at`, and on `ended` `data.end_time`. The docs say: "`end_time` is started_at plus duration, or null when the session has no recorded duration."
- `data.link` holds the session id in a URL. The backend does not store it.

### Events from the audit log

Sources: https://dev.webfu.se/session-api/, https://dev.webfu.se/webhooks/, https://dev.webfu.se/audit-log-app/.

- The extension writes each key event with `log()`. Webfuse sends it as `space.session.client_log_added` and retries it like any webhook. Webfuse keeps the delivery, so a backend outage loses no event. The extension queue could not do that: Webfuse clears `storage.session` at the session end (https://dev.webfu.se/extension-api/).
- Observed on 2026-12-04: `data` is the entry with `space_id` added. It has no session id and no entry time. `created_at` was about 1.3 s after the `log()` call. So the extension puts `session_id` in the entry.
- `occurred_at` is `created_at`, a Webfuse server time. A wrong participant clock does not move it. The docs do not say if a retry keeps `created_at`. We assume it does.
- The entry follows the event schema of the wire contract. Only `session_id` and `space_id` are extra. An entry that breaks a rule gets `200` and a warning.
- The session must exist, and must have started at most 24 hours before `created_at`. An ended session still takes entries, because a retry can arrive after the end.
- Unknown session: a retry of the `started` webhook can arrive after the entries of its session, and `audit_events` needs the session row. So the answer is `503` while `created_at` is less than 1 hour old, and Webfuse retries. After that it is `200` and a warning. Accepted risk: a participant who logs entries with unknown session ids adds failures toward the 300-failure limit.
- The participant controls the entry, as with the ingest body before. A participant can forge events for their own session.

### Signature check

The docs say: the signature is HMAC-SHA256 with the webhook secret, it is in the `webhook-signature` header, and "the payload dictionary is serialized as-is without any sorting". They do not state the encoding (hex or base64), or if the signed bytes are the gzipped or the plain body. Observed: on 2026-12-04, all 12 deliveries to production matched lower- or upper-case hex HMAC-SHA256 over the gunzipped body. Six of them were real Webfuse deliveries (`sequence_id` 3615 to 3620). No delivery matched another variant. The header prefix was not observed.

On a mismatch the handler logs the header length only, never the secret or the expected value.

### Writes

- A repeated `sequence_id` gets `200` and changes nothing.
- The `ended` payload holds every column, so repeats and any delivery order end in the same state.
- An end draws a new `change_seq`, so the streams see it (Live updates).

## Session authentication

The session id is the credential. Ingest accepts a request only for a session that a signed `space.session.started` webhook created.

### Rules

- The extension reads `sessionId` from `browser.webfuseSession.getSessionInfo()` and sends it in `X-Session-Id`.
- The session must exist and must have started at most 24 hours ago. Otherwise the answer is `401` `unknown session`. The age limit closes a session whose `ended` webhook never arrived.
- An ended session still takes events. The extension can hold events in its queue past the end, for example during a backend outage, or when the `ended` webhook arrives before the last POST. `occurred_at` stays inside the session (Event time).
- The webhook can arrive after the first event. The extension keeps the events and retries a `401` (`EXTENSION.md`, Forward).
- The Space is a Solo Space: one participant per session. So the session id also identifies the person.
- Trust boundary: anyone who knows a session id can write events to that session until 24 hours after its start, also after it ended. The participant has the id, so a participant can forge events for their own session. The id is also in the session URL (`data.link`), so it can be in the browser history and in shared links.

### Limits

- Ingest takes `application/json` only (Huma answers `415`). A browser then must send a preflight, so a `text/plain` "simple" POST cannot skip CORS.
- The checks before the body is read run in this order: CORS, per-IP limit, content type, session lookup with the per-session limit. The cheap checks come first.
- The rate limiters are in memory, per instance. With `max_scale` 2 the real limit can be twice the value. This is acceptable at this scale.
- Requests without `X-Nosey-Client-IP` share one per-IP key. This happens only without the gateway (`scripts/fake-session.sh` against `:8080`).

### Event time

- The extension sends the capture time in `at` and its clock at the send in the `X-Sent-At` header. The backend stores `occurred_at = received_at - (X-Sent-At - at)`.
- Only the difference of two extension times is used. So a wrong participant clock does not move the event, and an event that waited in the queue for any time keeps its real time. An earlier design compared `at` with the server clock and refused a gap over 5 minutes. That lost every event queued during an outage longer than 5 minutes.
- `occurred_at` is kept between the session `started_at` and `ended_at`. Those come from the Webfuse clock, so an event near an edge can move by the clock difference. A forged age cannot put an event outside its session.
- `X-Sent-At` more than 1 minute before `at`, or more than 24 hours after it, gets `422`. A smaller negative gap counts as 0, so an NTP correction between capture and send does not lose the event.
- Webfuse gives the extension no server time and no event times (https://dev.webfu.se/session-events/, https://dev.webfu.se/extension-api/). So the times must come from the extension clock.

### CORS

- The Webfuse docs say only that the background runs on "a dedicated extensions origin (`extensions.<your-domain>`)". They do not give the exact value. So `BACKEND_CORS_ORIGIN` starts as `*`. The access log holds the `Origin` of each request.
- The dashboard routes send no CORS headers. The dashboard calls them from its own origin through the gateway.

## Ingest body

- One event per request. The extension retries, so a repeated `id` in the same session gets `201` and is not stored again.
- `url` must be an absolute `http` or `https` URL. `form.action` can also be a relative reference. Any other scheme, such as `javascript:`, fails.

## URL handling at ingest

- `BACKEND_SENSITIVE_PATHS` is backend config, so a change needs no extension deploy.
- Redaction keeps the query keys and drops their values and the fragment. A query part without `=` can itself be a secret (`?<token>`), so a long one or one with unusual characters is dropped. The audit log is append-only, so a stored value can never be removed. That is why redaction happens before the insert.

## Database schema

- The grants are in `internal/migrations/grants.sql`, not in a goose migration. They run on every start, after the migrations, so a grant that drifted is reset at the next start.
- `nosey_app` can change only `sessions.ended_at` and `sessions.change_seq`. It cannot change or delete an audit row or a delivery row.
- `session_id`, `space_id` and `sequence_id` are `text`, because the Webfuse docs do not state the id formats.
- `seq` on `audit_events` is an identity column, so an insert by `nosey_app` needs no grant on its sequence.
- `change_seq` is not an identity column, because an update (a session end) must draw a new value too. So `nosey_app` has `USAGE` on its sequence.

### Migration at start

- The server migrates as the owner (`DATABASE_OWNER_URL`) before it opens the request pool. The trade-off (the owner password is in the container) is in `INFRA.md`, Database migrations.
- Both connections retry with backoff. Scaleway says private network connections "can occasionally fail" and tells you to add retry logic.
- The goose advisory lock stops two starting instances from migrating at the same time. `grants.sql` runs under the same lock key.

## Log queries

The dashboard reads sessions and events like a log viewer. The response shapes are in `backend/openapi.json`.

### Common parameters

- A filter can take several values: repeat the parameter (`kind=navigation&kind=form_submitted`). Values of one parameter are OR. Different parameters are AND.

### `GET /v1/sessions`

- Order: `seq DESC`. `seq` is the insert order of the webhook, so it is close to the `started_at` order.

### `GET /v1/events`

- Replay reads `order=asc` and paces by `occurred_at`. Within one session, `seq` order is the send order, because the extension sends one event at a time in capture order (`EXTENSION.md`, Forward).

### `GET /v1/events/facets`

- Each facet counts with every filter except its own, so a checked value does not hide the other values of its group.

### Query rules

- Pagination is keyset on `seq`, never `OFFSET`. An offset query reads and discards every skipped row, so it gets slower with depth. A keyset page costs the same at any depth, and new rows do not shift the pages.
- Facet filters use no index of their own. A query reads through `audit_events_by_seq` (`audit_events_by_session_and_seq` with a `session_id` filter) and skips rows that do not match. Add an index only when `EXPLAIN` shows a slow query.
- A late event (older `occurred_at`, inserted later) gets a new `seq`. It appears at its insert position, not at its `occurred_at`.

## Live updates (SSE)

`GET /v1/events/stream` sends new events and session changes. Older pages stay on REST.

- `after`, `Last-Event-ID` and the `id:` of each message are all `audit_events.seq`. The client passes `head_cursor` of the REST page as `after`, so no row is lost between the page and the stream. `after` exists because `EventSource` cannot set `Last-Event-ID` on its first connection.
- Each stream polls the database once a second. It holds no state outside its request, so it works with more than one instance.
- The poll window starts 200 values below the newest one sent (`dashboard.ResumeOverlap`). Why: concurrent writes draw `seq` in one order and can commit in another. A row with a lower `seq` can commit after the stream read a higher one. The next poll sends it. A row that commits more than 200 values out of order is missed. So `id:` values do not always increase, and the client drops rows it already holds by `id` (`WEB.md`).
- The first session read counts the 200 newest session changes as sent, because the client loaded the sessions before it opened the stream.
- `event: session` has no `id:`, so `Last-Event-ID` stays the `seq` of the last event. It goes to every stream, whatever its filters.
- After a reconnect, the client loads `GET /v1/sessions` again, because a new stream does not send older session changes.
- A database error or a shutdown ends the stream. The browser reconnects with `Last-Event-ID`. The Scaleway container timeout also cuts each stream after 300 seconds (`INFRA.md`).
- `: ping` every 15 seconds, so proxies do not close an idle connection.
- The stream clears the read deadline of its request. The sse package sets a 5 s write deadline per message, so a stuck client does not hold the stream.
