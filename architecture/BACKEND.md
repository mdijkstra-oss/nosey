# Backend architecture

Go module in `/backend`. Cross-part decisions (stack, wire contract, audit log, testing) are in `ARCHITECTURE.md`. Setup is in [`backend/README.md`](../backend/README.md).

## Layout

- One package per feature (slice) under `internal/`. A slice has a `Register(huma.API)` method. `cmd/server` calls it.
- A slice splits its files by role. `handler.go` holds what the slice gives to Huma: `Register` and, where the slice has them, the operations, their input structs, middleware, and the status code for a slice error. `store.go` holds all the SQL of the slice: the `Store` interface and `pgStore`. Each other file holds one concept and has its name (`url.go`, `signature.go`, `cursor.go`), or the name of the slice for its main rule (`events.go`, `webhook.go`). The response types that the store returns are in `types.go` (`dashboard`). A slice with one route, no SQL and no rules is one file with the slice name (`health`).
- A slice that needs a capability from another slice declares a small interface. `cmd/server` injects the implementation.
- The event type exists one time, in the shared package `internal/event`. The `events` slice (the entry that the extension logs) and the `dashboard` slice (the row that the dashboard reads) both use it. A slice does not import another slice, so the type cannot be in one of the two slices.
- Tests replace a store through the `export_test.go` file of the slice (`NewWithStore`), so the seam is not in the production build.
- A handler returns an unexpected error as it is. `hideServerErrors` (`cmd/server/router.go`) logs it and sends a bare `500`, so no database message reaches the client.
- On `SIGTERM` the server waits up to 10 seconds for open requests. Request contexts do not end at shutdown, so a webhook write in flight commits. Open SSE streams end when the shutdown starts. 🧪 `TestShutdownLetsAnInFlightWriteFinish`, `TestStreamEndsAtShutdown`

## Endpoints

| Method and path | Caller | Check |
|---|---|---|
| `GET /healthz` | Scaleway health check | none |
| `POST /webhooks/webfuse` | Webfuse | HMAC signature in `webhook-signature` |
| `GET /v1/sessions`, `GET /v1/events`, `/v1/events/facets`, `/v1/events/stream` | dashboard | basic auth in the gateway |

The backend checks no login. The gateway asks for basic auth on the dashboard routes (`GATEWAY.md`).

## Webhooks

Source: https://dev.webfu.se/webhooks/

- The envelope holds `category`, `created_at`, `data` and `sequence_id`.
- The webhook subscribes to `space.session.started`, `space.session.ended` and `space.session.client_log_added` (`INFRA.md`, Webfuse setup). The handler answers `200` to any other category, so Webfuse does not retry it.
- Webfuse owns this schema. The decoder ignores unknown fields here, unlike the wire contract.
- Webfuse counts a delivery as failed when no `2xx` arrives within 5 seconds. It retries immediately, then after 5, 10, 15 and 30 minutes, 1, 4, 8 and 12 hours, then every 24 hours for up to 7 days. After 300 failed requests it disables the webhook and emails the admins. So the handler only verifies, stores and returns.
- The docs do not say if Webfuse retries a `4xx` differently from a `5xx`, or if the 300 failures count per delivery or in total. So a signed delivery that the handler cannot use (not JSON, a missing or bad field) gets `200` and a warning in the log. A retry of the same body cannot succeed, and each failure moves the webhook closer to the limit.
- A bad signature still gets `401`. When the secret is wrong, Webfuse keeps retrying for 7 days, so a fixed secret still receives those deliveries. A `200` would lose them.
- Fields used: `data.session_id` (string), `data.space_id` (number in the example, stored as text), `data.started_at`, and on `ended` `data.end_time`. The docs say: "`end_time` is started_at plus duration, or null when the session has no recorded duration."
- `data.link` holds the session id in a URL. The backend does not store it.

### Events from the audit log

Sources: https://dev.webfu.se/session-api/, https://dev.webfu.se/webhooks/, https://dev.webfu.se/audit-log-app/.

- The extension writes each key event with `log()`. Webfuse sends it as `space.session.client_log_added` and retries it like any webhook, for up to 7 days. So a shorter backend outage loses no event of a session that the backend knows. The exception is an entry for an unknown session (below). The extension queue could not do that: Webfuse clears `storage.session` at the session end (https://dev.webfu.se/extension-api/).
- Observed on 2026-12-04: `data` is the entry with `space_id` added. It has no session id and no entry time. `created_at` was about 1.3 s after the `log()` call. So the extension puts `session_id` in the entry.
- `occurred_at` is `created_at`, a Webfuse server time. A wrong participant clock does not move it. The docs do not say if a retry keeps `created_at`. We assume it does.
- `occurred_at` (Webfuse time) is the time in the lists and in the two limits below (24 hours, 1 hour). `at` (browser time of the capture) gives the order and the pace in the replay of one session, and nothing else. Why: a slow network or a retry moves `occurred_at`, so the gaps in a replay would be wrong. A wrong participant clock moves only `at`.
- The entry follows the event schema of the wire contract. Only `session_id` and `space_id` are extra. An entry that breaks a rule gets `200` and a warning in the log.
- Accepted risk: the raw entry is not kept, so a refused entry is gone. The warning is its only trace. It names the field and the rule, never the value.
- The session must exist, and must have started at most 24 hours before `created_at`. An ended session still takes entries, because a retry can arrive after the end.
- Unknown session: a retry of the `started` webhook can arrive after the entries of its session, and `audit_events` needs the session row. So the answer is `503` while `created_at` is less than 1 hour old, and Webfuse retries. After that the answer is `200` and a warning, and the backend drops the entry. So the backend loses an entry that is over 1 hour old and still arrives before the `started` webhook of its session. That can happen after an outage of more than 1 hour: the docs do not say in which order Webfuse sends the retries.
- Accepted risk: an entry with a made-up session id gets `503` on each try in that hour, and each `503` is a failure toward the 300-failure limit. So entries with unknown session ids can bring the webhook to the limit, and Webfuse then disables it for every session.

### Signature check

The docs say that the signature is HMAC-SHA256 with the webhook secret, in the `webhook-signature` header. They also say: "the payload dictionary is serialized as-is without any sorting". They do not state the encoding (hex or base64), or if the signed bytes are the gzipped or the plain body. Observed: on 2026-12-04, all 12 deliveries to production matched lower- or upper-case hex HMAC-SHA256 over the gunzipped body. Six of them were real Webfuse deliveries (`sequence_id` 3615 to 3620). No delivery matched another variant. No delivery had a prefix in the header, so the code accepts none.

On a mismatch the handler logs the header length only, never the secret or the expected value.

### Writes

- A repeated `sequence_id` of a session webhook gets `200` and changes nothing. A client log entry has another key: the event `id` in its session (Event rules).
- The `ended` payload holds every column, so repeats and any delivery order end in the same state.
- An end draws a new `change_seq`, so the streams see it (Live updates).

## Event rules

- The entry names its own session, and the backend cannot check who wrote it. So a participant can forge events for each session that the backend knows, not only for their own, until 24 hours after its start. The Space is a Solo Space: one participant per session.
- `url` must be an absolute `http` or `https` URL. `form.action` can also be a relative reference. Any other scheme, such as `javascript:`, fails.
- The backend stores a repeated `id` in the same session once.
- The list of sensitive words is the default of `BACKEND_SENSITIVE_PATHS` in `cmd/server/config.go`. Production sets no value, so the code holds the one list. A change needs a backend deploy and no extension deploy.
- A path is sensitive when a listed word is one full segment of it, at any place. `/checkout` marks `/en/checkout` and `/checkout/step2`, not `/checkouts`. Why not a prefix: a site can put a language or an account segment before the word.
- Redaction happens before the insert. The stored URL is the origin and the path pattern, so `path` equals `path_pattern`: a path with an id is never stored. The rule, its reason and its known limit are in `ARCHITECTURE.md` (Security).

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
- A session without an end is `live` until 24 hours after its start, then `stale` (`event.MaxSessionAge`). Why: without the limit, a lost `ended` webhook leaves the session live forever, and only a session that is not live opens in the player. It is the same limit after which a session takes no entries (Events from the audit log).
- The backend calculates the status at each read, with the database clock. No row changes when a session becomes stale, so the stream sends no message for it. The dashboard shows it at the next load of the sessions.
- The `status` filter exists for the "Live only" switch of the dashboard. Without it, a live session older than the newest page is absent.
- The `session_id` filter exists for a page URL with `replay=<session id>`: the page loads that one session before it opens the player (`WEB.md`, Replay).

### `GET /v1/events`

- Replay reads `order=asc`, then takes its order and its pace from `at` (Events from the audit log). `seq` is the arrival order, not the capture order: a retried delivery gets a later `seq`. The docs do not say if retries keep the order of the deliveries.

### `GET /v1/events/facets`

- Each facet counts with every filter except its own, so a checked value does not hide the other values of its group.

### Query rules

- Pagination is keyset on `seq`, never `OFFSET`. An offset query reads and discards every skipped row, so it gets slower with depth. A keyset page costs the same at any depth, and new rows do not shift the pages.
- Facet filters use no index of their own. A query reads through `audit_events_by_seq` (`audit_events_by_session_and_seq` with a `session_id` filter) and skips rows that do not match. Add an index only when `EXPLAIN` shows a slow query.
- A late event (older `occurred_at`, inserted later) gets a new `seq`, so the API returns it at its insert position. The dashboard sorts the rows that it holds by `occurred_at`, so the user sees it at its time. The pages stay keyed by `seq`. So a late event can belong between rows of a page that is not loaded yet. Until that page loads, the event shows at the end of the loaded rows.
- The dashboard reads and the webhook writes share one pool. `DATABASE_POOL_SIZE` and `DATABASE_STATEMENT_TIMEOUT` bound it, so slow dashboard queries cannot hold every connection. `infra/container.tf` sets both for production.

## Live updates (SSE)

`GET /v1/events/stream` sends new events and session changes. Older pages stay on REST.

- `after`, `Last-Event-ID` and the `id:` of each message are all `audit_events.seq`. The client passes `head_cursor` of the REST page as `after`, so no row is lost between the page and the stream. `after` exists because `EventSource` cannot set `Last-Event-ID` on its first connection.
- Each stream polls the database once a second. It holds no state outside its request, so it works with more than one instance.
- The poll window starts 200 values below the newest `seq` that the stream read (`dashboard.ResumeOverlap`). Why: concurrent writes draw `seq` in one order and can commit in another. A row with a lower `seq` can commit after the stream read a higher one. The next poll sends it. The stream misses a row that commits more than 200 values out of order. So `id:` values do not always increase, and the client drops rows it already holds by `id` (`WEB.md`).
- The first session read counts the 200 newest session changes as sent, because the client loaded the sessions before it opened the stream.
- `event: session` has no `id:`, so `Last-Event-ID` stays the `seq` of the last event. It goes to every stream, whatever its filters.
- At each stream open, also after a reconnect, the client loads `GET /v1/sessions` again, because a new stream does not send older session changes.
- A database error or a shutdown ends the stream. The browser reconnects with `Last-Event-ID`. The Scaleway container timeout also cuts each stream after 300 seconds (`INFRA.md`).
- `: ping` every 15 seconds, so proxies do not close an idle connection.
- The stream clears the read deadline of its request. The sse package sets a 5 s write deadline per message, so a stuck client does not hold the stream.
