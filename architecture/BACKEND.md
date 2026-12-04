# Backend architecture

Go module in `/backend`, module path `github.com/mdijkstra-oss/nosey/backend`. Cross-part decisions (stack, wire contract, audit log, testing) are in `ARCHITECTURE.md`.

## Layout

```
backend/
  cmd/server/
    main.go            start-up: config, migrate, connect, build slices, serve
    config.go          environment variables
    router.go          Huma API on chi, access log
    server.go          HTTP server with graceful shutdown
  internal/
    health/            GET /healthz
    webhook/           POST /webhooks/webfuse
    ingest/            POST /v1/events, URL handling
    dashboard/         sessions, events, facets, SSE stream
    wiretime/          the wire time format, shared by ingest and dashboard
    migrations/        embedded goose migrations (00001_init.sql to 00004_session_change_seq.sql), grants.sql, Run
    postgres/          Connect: a pool, after a wait with backoff until the database answers
    pgtest/            test helper: a migrated test database per role, or a skip
  analyzers/
    givenwhenthen/     go/analysis analyzer for the test layout (ARCHITECTURE.md, Testing)
    cmd/givenwhenthen/ vet tool that runs it (make vet)
  scripts/             fake-session.sh
  Dockerfile
  .go-arch-lint.yml
```

- One package per feature under `internal/`. A slice has a `Register(huma.API)` method. `cmd/server` calls it.
- Every slice uses the same file roles. `handler.go` holds the HTTP side only: `Register`, the Huma operations, input and output structs, middleware, and the map from slice errors to status codes.
- A handler returns an unexpected error as it is. `hideServerErrors` (`cmd/server/router.go`) logs it and sends the client a bare `500`, so no database message reaches the client.
- `store.go` holds the SQL only: the `Store` interface and `pgStore`. The other files hold the slice rules. Each file has the name of its concept, for example `ingest.go`, `url.go`, `signature.go`, `cursor.go`.
- Each slice builds its Postgres store from the app pool: `ingest.New(pool, cfg, log)`, `webhook.New(pool, secret, log)`, `dashboard.New(pool, cfg, log)`.
- On `SIGTERM` the server stops new connections and waits up to 10 seconds for open requests. Request contexts do not end at shutdown, so an ingest or webhook write that is in flight commits. The open SSE streams end when the shutdown starts (`dashboard.Config.Shutdown`). 🧪 `TestShutdownLetsAnInFlightWriteFinish`, `TestStreamEndsAtShutdown`
- Tests replace a store through the `export_test.go` file of the slice (`NewWithStore`). These seams are not in the production build.
- The import rules are in `backend/.go-arch-lint.yml` only. Summary: a slice imports the shared package `wiretime` only (and `pgtest` in tests). A shared package imports no slice. Only `cmd/` and `migrations` import `postgres`. Only `cmd/` imports slices.
- Libraries do the plumbing: Huma v2 on chi (routing, input parsing, validation, errors, SSE), `Masterminds/squirrel` (SQL builder), `caarlos0/env` (config), `rs/cors`, `tollbooth` (rate limits), `cenkalti/backoff` (start retries), `pressly/goose` (migrations).
- A slice that needs a capability from another slice declares a small interface. `cmd/server` injects the implementation.
- The Go version is the latest stable release at build time, pinned with the `toolchain` line in `go.mod`.

## Configuration

| Name | Meaning | Default |
|---|---|---|
| `PORT` | HTTP port | `8080` |
| `DATABASE_URL` | app role connection | required |
| `DATABASE_OWNER_URL` | owner role connection, migration at start only | required |
| `WEBFUSE_WEBHOOK_SECRET` | webhook signature key | required |
| `BACKEND_CORS_ORIGIN` | allowed origin for ingest | `*` |
| `BACKEND_SENSITIVE_PATHS` | comma-separated path prefixes | `/checkout,/billing,/settings` |
| `BACKEND_API_DOCS` | serves `/openapi.json`, `/openapi.yaml` and `/docs`. Local only, production leaves it unset | `false` |

The backend does not hold `WEBFUSE_SPACE_KEY`. No backend flow calls the Webfuse REST API.

## Endpoints

| Method and path | Caller | Check | Success |
|---|---|---|---|
| `GET /healthz` | Scaleway health check | none | `200` |
| `POST /webhooks/webfuse` | Webfuse | HMAC signature in `webhook-signature` | `200` |
| `OPTIONS /v1/events` | browser preflight | none | `204` |
| `POST /v1/events` | extension background | live session id in `X-Session-Id` | `201` |
| `GET /v1/sessions` | dashboard | basic auth in the gateway | page of sessions |
| `GET /v1/events` | dashboard | basic auth in the gateway | page of events |
| `GET /v1/events/facets` | dashboard | basic auth in the gateway | counts per facet value |
| `GET /v1/events/stream` | dashboard | basic auth in the gateway | SSE stream |

- The backend has no public endpoint. Every request except the Scaleway health check comes through the gateway (`GATEWAY.md`).

- Errors are RFC 9457 problem details (`application/problem+json`), the Huma default: `status`, `title`, `detail` and, for validation, `errors` with `location` (for example `body.url`, `query.cursor`) and `message`.
- A body or query that breaks a rule gets `422`. A body that is not JSON gets `400`.
- A wrong method gets `405`. An unknown path gets `404`.
- In production (`BACKEND_API_DOCS` unset) the API serves no OpenAPI document, docs page or schema routes. Responses hold no `$schema` field and no `Link` header.
- The same OpenAPI document is committed as `backend/openapi.json`. It is the source of the TypeScript types (`ARCHITECTURE.md`, Wire contract).

## Dashboard authentication

- The backend does not check a login. The gateway asks for basic auth before a request reaches a dashboard route (`GATEWAY.md`, Login).
- The backend has no public endpoint, so the gateway is the only way to the dashboard routes.

## Webhooks

Source: https://dev.webfu.se/webhooks/

- The envelope holds `category`, `created_at`, `data` and `sequence_id`.
- The webhook is created with the Webfuse REST API and subscribes to `space.session.started` and `space.session.ended` only (see `INFRA.md`, Webfuse setup). The handler answers `200` and ignores any other category, so Webfuse does not retry it.
- Webfuse owns this schema. The decoder ignores unknown fields here, unlike the wire contract.
- Webfuse counts a delivery as failed when no `2xx` arrives within 5 seconds. It retries for up to 7 days and disables the webhook after 300 failures. The handler verifies, stores and returns. It does no other work.
- Fields used: `data.session_id` (string), `data.space_id` (number in the example, stored as text), `data.started_at`, and on `ended` `data.end_time`. The docs say: "`end_time` is started_at plus duration, or null when the session has no recorded duration."
- `data.link` holds the session id in a URL. The backend does not store it.

### Signature check

The docs say: the signature is HMAC-SHA256 with the webhook secret, it is in the `webhook-signature` header, and "the payload dictionary is serialized as-is without any sorting". They do not state the encoding (hex or base64), or if the signed bytes are the gzipped or the plain body. Observed: on 2026-12-04, all 12 deliveries to production matched lower- or upper-case hex HMAC-SHA256 over the gunzipped body. Six of them were real Webfuse deliveries (`sequence_id` 3615 to 3620). No delivery matched another variant. The header prefix was not observed.

1. Read the raw body, at most 1 MiB. If it starts with the gzip magic bytes, gunzip it.
2. Strip a known prefix from the header value (`sha256=`, `v1,`).
3. Compute HMAC-SHA256 over the plain body.
4. Accept when the header equals this value in hex, in any case. Compare in constant time. Reject base64 and a signature over the gzipped body.
5. On a mismatch, log the header length, never the secret or the expected value. Return `401`.

`backend/internal/webhook/testdata/` holds one `space.session.started` and one `space.session.ended` body with the fields from the docs. The handler test gzips and signs each one as Webfuse does.

### Writes

- Dedupe: `INSERT INTO webhook_deliveries (sequence_id) … ON CONFLICT DO NOTHING`. If no row was inserted, the delivery is a repeat: return `200` and do nothing.
- `started`: `INSERT INTO sessions … ON CONFLICT (session_id) DO NOTHING`.
- `ended`: `INSERT INTO sessions … ON CONFLICT (session_id) DO UPDATE SET ended_at = EXCLUDED.ended_at WHERE sessions.ended_at IS NULL`, with `ended_at = COALESCE(data.end_time, envelope created_at)`. An ended session therefore always gets an end time.
- The `ended` payload holds `session_id`, `space_id` and `started_at`, so it can create the row. Repeats and any delivery order end in the same state.
- An end sets `change_seq = nextval('sessions_change_seq')`. An insert draws it from the column default. The streams poll by `change_seq` (see Live updates).

## Session authentication

The session id is the credential. The backend accepts an ingest request only for a session it learned about from a signed `space.session.started` webhook and that has not ended.

Each request to the backend passes the gateway. The diagram leaves the gateway out.

```mermaid
sequenceDiagram
    autonumber
    participant U as User browser
    participant W as Webfuse
    participant B as Backend
    participant D as Database
    participant X as Extension background
    participant C as Content script

    Note over U,C: Session start
    U->>W: open Space URL
    W->>X: start extension in the session
    W->>B: POST /webhooks/webfuse (space.session.started, signed)
    B->>B: check HMAC, check sequence_id is new
    B->>D: insert session (live)
    B-->>W: 200
    X->>W: getSessionInfo()
    W-->>X: sessionId

    Note over C,B: Activity
    C->>C: capture, classify
    C->>X: runtime.sendMessage(key event)
    X->>B: POST /v1/events (X-Session-Id)
    B->>B: rate limit per IP, content type
    B->>D: session live?
    B->>B: rate limit per session, body size limit, validate body, redact URL
    B->>D: insert audit event
    B-->>X: 201

    Note over U,C: Session end
    W->>B: POST /webhooks/webfuse (space.session.ended, signed)
    B->>D: mark session ended
    B-->>W: 200
    X->>B: POST /v1/events (X-Session-Id)
    B-->>X: 401
```

### Rules

- The extension reads `sessionId` from `browser.webfuseSession.getSessionInfo()` and sends it in the `X-Session-Id` header.
- The backend accepts the request only when the session exists (from a signed webhook), has not ended, and started at most 24 hours ago (`ingest.MaxSessionAge`). Otherwise it returns `401` with the detail `unknown session`. The age limit closes a session whose `ended` webhook never arrived.
- The webhook can arrive after the first event. The background keeps unsent events and retries a `401` (see `EXTENSION.md`, Forward).
- The Space is a Solo Space: one participant per session. So the session id also identifies the person.
- Trust boundary: anyone who knows a live session id can write events to that session. The participant has the id, so a participant can forge events for their own session. The id is also part of the session URL (`data.link` in the webhook), so it can be in the browser history and in shared links.

### Limits

| Limit | Value | Where |
|---|---|---|
| Body size | 16 KiB | Huma `MaxBodyBytes`, when the body is read, after the session checks. `413` |
| Content type | `application/json` only | Huma reads only the JSON format and answers `415` to any other type (`huma/api.go`, `Unmarshal`). A browser then must send a preflight, so a `text/plain` "simple" POST cannot skip CORS |
| Session age | at most 24 hours after `started_at` | at the session lookup. `401` |
| Requests per client IP | 20 per second, burst 40 | before the session lookup. `429` |
| Requests per session | 10 per second, burst 30 | after the session lookup. `429` |
| `occurred_at` skew | at most 5 minutes from server time | after decoding. `422` at `body.at` |

The checks before the body is read are Huma operation middlewares, in this order: CORS, per-IP limit, content type, session lookup with the per-session limit. The rate limiters (`tollbooth`, a token bucket per key) are in memory, per instance.

- The per-IP limit keys on the `X-Nosey-Client-IP` header only (`ingest.ClientIPHeader`). The gateway writes it from `X-Real-IP`, which Scaleway sets, and overwrites any value the client sent (`GATEWAY.md`, Client address). `X-Forwarded-For` plays no part, so its undocumented handling by Scaleway does not matter. 🧪 `TestHandlerRateLimitsOnTheClientHeaderOnly`
- A client cannot reach the backend directly, so a client cannot write the header.
- The access log holds the key as `client_ip`, so a deploy can check that two clients get two keys.
- All requests without the header share one key, so the limit still holds for them. The gateway always sets the header. With `go run` and no gateway (`scripts/fake-session.sh` against `:8080`), all requests share the one bucket of 20 per second, burst 40.
- Ingest responses carry no rate limit headers. With `max_scale` 2, the real limit can be twice the value. This is acceptable for this scale.

### CORS

CORS is a browser rule, not a security control here. A client outside a browser ignores it. The session id is the control.

- `github.com/rs/cors` applies the policy: origin `BACKEND_CORS_ORIGIN` (`*` allowed), method `POST`, headers `Content-Type` and `X-Session-Id`, max age 600, no credentials. A preflight (`OPTIONS /v1/events` with `Access-Control-Request-Method`) gets `204` without auth and echoes the allowed method and headers it asked for. `POST /v1/events` gets `Access-Control-Allow-Origin`. A request from an origin that is not allowed gets no CORS headers.
- The Webfuse docs say only that the background runs on "a dedicated extensions origin (`extensions.<your-domain>`)". They do not give the exact value. So `BACKEND_CORS_ORIGIN` starts as `*`.
- The access log holds the `Origin` of each request. After the first real session, set `BACKEND_CORS_ORIGIN` to the value that ingest requests carry.
- The dashboard routes send no CORS headers. The dashboard calls them from its own origin through the gateway (see `GATEWAY.md`).

## Ingest body

One event per request. JSON, `Content-Type: application/json`. Unknown fields fail. `TestHandlerRefusesBadBodies` sends a body that breaks each rule below.

```json
{
  "id": "7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11",
  "kind": "navigation",
  "at": "2026-12-03T12:00:00.000Z",
  "url": "https://shop.example.com/checkout?step=2"
}
```

```json
{
  "id": "0c7b0a8e-5d3e-4c47-8f0a-6b0a3d9f1e22",
  "kind": "form_submitted",
  "at": "2026-12-03T12:00:05.120Z",
  "url": "https://shop.example.com/checkout",
  "form": { "id": "checkout", "name": "checkout", "action": "https://shop.example.com/pay", "method": "post", "field_count": 7 }
}
```

| Field | Rule |
|---|---|
| `id` | UUID. Created by the extension with `crypto.randomUUID()`. Stored as `client_event_id` |
| `kind` | `navigation` or `form_submitted` |
| `at` | RFC 3339 with milliseconds, UTC. Stored as `occurred_at` |
| `url` | absolute `http` or `https` URL, at most 2048 characters |
| `form` | required for `form_submitted`, not allowed for `navigation`. The body schema is a `oneOf` on `kind`, one schema per kind, so Huma checks this. In Go, `Event` holds the shared fields and a `Detail` with one type per kind (`ingest/event.go`). The dashboard `Event` has the same shape |
| `form.id`, `form.name` | optional, at most 256 characters |
| `form.action` | optional, at most 2048 characters. An absolute `http` or `https` URL, or a relative reference (no scheme). Any other scheme, such as `javascript:`, fails |
| `form.method` | `get`, `post` or `dialog` |
| `form.field_count` | integer, 0 to 500 |

The response is `201` with no body, also for a repeat (same `id` in the same session).

## URL handling at ingest

Ingest turns `url` into columns, and it redacts `url` and `form.action` before it stores anything.

1. `host`: the host name, lower case.
2. `path`: the path, without the query string and the fragment.
3. `path_pattern`: `path` with id-like segments replaced by `:id`. A segment is id-like when it is all digits, a UUID, hex with 8 or more characters, or 16 or more characters that mix letters and digits. Example: `/user/123/orders/9f2c41aa` becomes `/user/:id/orders/:id`.
4. `is_sensitive`: true when `path` equals a configured prefix or starts with that prefix followed by `/`, case-insensitive. `/checkout` matches `/checkout` and `/checkout/step2`, not `/checkouts`.

Redaction: the stored URL keeps the query keys and drops their values and the fragment. `https://a.example/reset?token=abc&email=x%40y.z#top` is stored as `https://a.example/reset?token&email`. A query part without `=` can itself be a secret (`?<token>`). It is dropped when it is longer than 32 characters or holds a character outside `[A-Za-z0-9_.-[]]`. The audit log is append-only, so a value that is stored once can never be removed. This is why redaction happens before the insert.

The sensitive list is backend configuration (`BACKEND_SENSITIVE_PATHS`). A change needs no extension deploy.

## Database schema

PostgreSQL 17 on Scaleway Managed Database. Database `nosey`. Roles: `nosey_owner` owns the tables, `nosey_app` serves requests.

```sql
CREATE TABLE IF NOT EXISTS sessions (
    session_id  text        PRIMARY KEY,
    space_id    text        NOT NULL,
    started_at  timestamptz NOT NULL,
    ended_at    timestamptz
);

CREATE INDEX IF NOT EXISTS sessions_by_start_time      ON sessions (started_at DESC, session_id DESC);
CREATE INDEX IF NOT EXISTS open_sessions_by_start_time ON sessions (started_at DESC, session_id DESC) WHERE ended_at IS NULL;

CREATE TABLE IF NOT EXISTS webhook_deliveries (
    sequence_id  text        PRIMARY KEY,
    received_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_events (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id       text        NOT NULL REFERENCES sessions (session_id),
    client_event_id  uuid        NOT NULL,
    kind             text        NOT NULL CHECK (kind IN ('navigation', 'form_submitted')),
    occurred_at      timestamptz NOT NULL,
    received_at      timestamptz NOT NULL DEFAULT now(),
    host             text        NOT NULL,
    path             text        NOT NULL,
    path_pattern     text        NOT NULL,
    is_sensitive     boolean     NOT NULL,
    payload          jsonb       NOT NULL,
    UNIQUE (session_id, client_event_id)
);

CREATE INDEX IF NOT EXISTS audit_events_by_time             ON audit_events (occurred_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS audit_events_by_session_and_time ON audit_events (session_id, occurred_at, id);

-- 00002_audit_event_seq.sql
ALTER TABLE audit_events ADD COLUMN seq bigint GENERATED ALWAYS AS IDENTITY;
CREATE UNIQUE INDEX audit_events_by_seq ON audit_events (seq);

-- 00003_seq_cursors.sql (existing sessions get their seq in started_at, session_id order)
ALTER TABLE sessions ADD COLUMN seq bigint GENERATED ALWAYS AS IDENTITY;
CREATE UNIQUE INDEX sessions_by_seq ON sessions (seq);
CREATE INDEX audit_events_by_session_and_seq ON audit_events (session_id, seq);
DROP INDEX sessions_by_start_time, open_sessions_by_start_time, audit_events_by_time, audit_events_by_session_and_time;

-- 00004_session_change_seq.sql
CREATE SEQUENCE sessions_change_seq;
ALTER TABLE sessions ADD COLUMN change_seq bigint NOT NULL DEFAULT nextval('sessions_change_seq');
ALTER SEQUENCE sessions_change_seq OWNED BY sessions.change_seq;
CREATE UNIQUE INDEX sessions_by_change_seq ON sessions (change_seq);

REVOKE ALL ON sessions, webhook_deliveries, audit_events FROM PUBLIC;
REVOKE ALL ON sessions, webhook_deliveries, audit_events FROM nosey_app;
GRANT SELECT, INSERT              ON sessions           TO nosey_app;
GRANT UPDATE (ended_at, change_seq) ON sessions         TO nosey_app;
GRANT SELECT, INSERT              ON webhook_deliveries TO nosey_app;
GRANT SELECT, INSERT              ON audit_events       TO nosey_app;
REVOKE ALL ON SEQUENCE audit_events_seq_seq, sessions_seq_seq FROM PUBLIC, nosey_app;
REVOKE ALL ON SEQUENCE sessions_change_seq FROM PUBLIC, nosey_app;
GRANT USAGE ON SEQUENCE sessions_change_seq TO nosey_app;
```

- The grants are in `internal/migrations/grants.sql`, not in a goose migration. They run on every start, after the migrations. A grant that drifted (for example from a Scaleway privilege change) is reset at the next start.
- `nosey_app` can change only `sessions.ended_at` and `sessions.change_seq`. It cannot change or delete an audit row or a delivery row.
- `session_id`, `space_id` and `sequence_id` are `text`, because the Webfuse docs do not state the id formats.
- `seq` is the page cursor (Log queries) and, on `audit_events`, the stream position (Live updates). It is an identity column, so an `INSERT` by `nosey_app` draws from its sequence without a grant on the sequence.
- `change_seq` is the stream position of a session. Each insert and each end draws a new value. It is not an identity column, because an update must draw a new value too. So `nosey_app` has `USAGE` on its sequence.
- `payload` holds the validated, redacted event body. The columns hold the fields that queries filter on.

### Migration at start

`cmd/server` calls `migrations.Run(ctx, DATABASE_OWNER_URL, log)` before it opens the request pool. `Run` does these steps:

1. Connect with `DATABASE_OWNER_URL`. `postgres.Connect` retries with backoff (1 s, doubling, at most 10 s) for up to 60 s, then the start fails. Scaleway says private network connections "can occasionally fail" and tells you to add retry logic.
2. `github.com/pressly/goose/v3` applies the embedded migrations that are not applied yet, each in one transaction. Its Postgres session locker takes an advisory lock on a fixed key, so two instances that start together do not migrate at the same time.
3. Run `grants.sql` in one transaction that holds `pg_advisory_xact_lock` on the same key.
4. Unlock and close the owner connection. The start gives up after 2 minutes in total, including the wait for the lock.

Then `cmd/server` opens the request pool with `postgres.Connect(ctx, DATABASE_URL, log)`, with the same retry rule.

`00001_init.sql` uses `IF NOT EXISTS`, because databases created before goose already hold the tables.

The trade-off of this design (the owner password is in the container) is in `INFRA.md`, Database migrations.

## Log queries

The dashboard reads sessions and events like a log viewer. The backend serves filtered pages.

### Common parameters

- A filter can take several values: repeat the parameter (`kind=navigation&kind=form_submitted`). Values of one parameter are OR. Different parameters are AND.
- `limit`: default 100, at most 500.
- `cursor`: the `seq` of the last row of the previous page, an integer (`cursor=1234`). The response gives it as `next_cursor`. Without `cursor`, the query returns the first page.
- A bad value (unknown `kind`, `limit=0`, `cursor=0`, `cursor=abc`) gets `422`.

### `GET /v1/sessions`

- No filters. The dashboard lists all sessions.
- Order: `seq DESC`. The next page is `seq < cursor`. `seq` is the insert order of the webhook, so it is close to the `started_at` order.
- Response:

```json
{
  "items": [
    { "session_id": "sZQM9askvSCqSa2I2cJfQJujA", "space_id": "23", "started_at": "2026-12-03T12:00:00.000Z", "ended_at": null, "status": "live" }
  ],
  "next_cursor": 8
}
```

### `GET /v1/events`

- Filters: `session_id`, `kind`, `host`, `path_pattern`, `is_sensitive` (`true` or `false`).
- `order`: `desc` (default, newest `seq` first) or `asc` (oldest first, for replay).
- `desc`: `WHERE seq < cursor ORDER BY seq DESC`. `asc`: `>` and `ASC`.
- Replay reads `asc` and paces by `occurred_at`. Within one session, `seq` order is the send order. The extension sends one event at a time from one queue, in capture order (`EXTENSION.md`, Forward).
- Response:

```json
{
  "items": [
    {
      "id": "1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed",
      "session_id": "sZQM9askvSCqSa2I2cJfQJujA",
      "kind": "form_submitted",
      "occurred_at": "2026-12-03T12:00:05.120Z",
      "received_at": "2026-12-03T12:00:05.300Z",
      "url": "https://shop.example.com/checkout",
      "host": "shop.example.com",
      "path": "/checkout",
      "path_pattern": "/checkout",
      "is_sensitive": true,
      "form": { "id": "checkout", "name": "checkout", "action": "https://shop.example.com/pay", "method": "post", "field_count": 7 }
    }
  ],
  "head_cursor": 42,
  "next_cursor": 17
}
```

- `head_cursor` is the highest `seq` in `audit_events` when the query ran, read before the page. It is `0` when the table is empty. The client passes it to the stream as `after`.
- `form` is present only when `kind` is `form_submitted`. `url` and `form.action` are the redacted values.
- `next_cursor` is `null` on the last page.

### `GET /v1/events/facets`

- Takes the same filters as `GET /v1/events`, without `order`, `cursor` and `limit`.
- Each facet counts with every filter applied except its own. A checked value then does not hide the other values of the same group.
- At most 50 values per facet, highest count first.
- Response:

```json
{
  "kind":         [{ "value": "navigation", "count": 120 }, { "value": "form_submitted", "count": 8 }],
  "host":         [{ "value": "shop.example.com", "count": 128 }],
  "path_pattern": [{ "value": "/checkout", "count": 14 }],
  "is_sensitive": [{ "value": true, "count": 14 }, { "value": false, "count": 114 }],
  "session_id":   [{ "value": "sZQM9askvSCqSa2I2cJfQJujA", "count": 128 }]
}
```

| Checkbox group (dashboard) | Facet |
|---|---|
| Type | `kind` |
| Domain | `host` |
| Path | `path_pattern` |
| Sensitive | `is_sensitive` |
| Session | `session_id` |

### Query rules

- Pagination is keyset on `seq`, never `OFFSET`. An offset query reads and discards every skipped row, so it gets slower with depth. A keyset query starts at the index position, so each page costs the same. New rows do not shift the pages.
- Facet filters and `from`/`to` use no index of their own. A query reads through `audit_events_by_seq` (`audit_events_by_session_and_seq` with a `session_id` filter) and skips rows that do not match. A new index is added only when `EXPLAIN` shows a slow query.
- `seq` is unique, so it needs no tie-break.
- A late event (older `occurred_at`, inserted later) gets a new `seq`. It appears at its insert position, not at its `occurred_at`.

## Live updates (SSE)

`GET /v1/events/stream` sends new events and session changes. Older pages stay on REST.

- Takes the same filters as `GET /v1/events`, plus `after=<seq>`. `after` is required. `after=0` sends every matching row first.
- `after`, `Last-Event-ID` and the `id:` of each message are the same number: `audit_events.seq`, the number that `GET /v1/events` uses as cursor.
- Start position: the `Last-Event-ID` header if present, else `after`. The client passes `head_cursor` from its first REST page as `after`, so no row is lost between the REST page and the stream. `EventSource` cannot set `Last-Event-ID` on its first connection, which is why `after` exists.

Polling:

- Each stream polls the database once a second (`dashboard.PollInterval`). Each poll reads the matching `audit_events` with `seq` above the window start, and all `sessions` with `change_seq` above the window start. It reads in pages of 500 (`dashboard.StreamPage`) until a page comes back short.
- The window starts 200 values below the newest one the stream sent (`dashboard.ResumeOverlap`). The stream keeps the keys and values it sent inside the window and skips them. A session gets a new `change_seq` at its end, so the stream sends it again then.
- Why the window: concurrent writes draw `seq` in one order and can commit in another. A row with a lower `seq` can commit after the stream read a higher one. The next poll sends it. A row that commits more than 200 values out of order is missed.
- The first event poll starts at `n - 200` for start position `n`. The client gets up to 200 `seq` values again and drops the rows it already holds by `id` (`WEB.md`).
- The first session read takes the 200 newest session changes and counts them as sent, because the client loaded the sessions before it opened the stream.
- A stream holds no state outside its request, so this works with more than one instance and needs no connection between requests.
- The stream ends when the request ends or when the server shuts down (`dashboard.Config.Shutdown`). A database error ends the stream. The browser then reconnects with `Last-Event-ID`.

Messages:

```
event: audit_event
id: <seq of the row>
data: <event JSON, same shape as one item of GET /v1/events>

event: session
data: <session JSON, same shape as one item of GET /v1/sessions>

: ping
```

- `audit_event` messages respect the filters. `session` messages go to every open stream, whatever its filters.
- A `session` message has no `id:` line, so `Last-Event-ID` stays the `seq` of the last event row.
- A row that commits late comes after rows with a higher `seq`, so the `id:` values are not always increasing.
- The stream sends `: ping` every 15 seconds, so proxies do not close an idle connection.
- After a reconnect, the client loads `GET /v1/sessions` again, because a new stream does not send the session changes from before it opened.
- Each stream is one goroutine on `huma/v2/sse`. It clears the read deadline for its own request. The sse package sets a 5 s write deadline per message, so a stuck client does not hold the stream. The server `WriteTimeout` still applies to normal requests.
- The Scaleway container timeout cuts each stream after 300 seconds. The browser reconnects by itself with `Last-Event-ID`.

## Local development

- `make up` in `backend/` starts `postgres:17` from `infra/local/compose.yaml` and creates the two roles (`INFRA.md`, Local database).
- `make dev` in `backend/` runs the server with live reload (`air`, pinned in the `Makefile` and run with `go run`, so its dependencies stay out of `go.mod`. Config in `.air.toml`). It rebuilds and restarts on every `.go` or `.sql` change. It reads `backend/.env` (copy of `.env.example`). `github.com/joho/godotenv` loads it and does not replace a variable that the environment already holds. A missing file is not an error.
- `scripts/fake-session.sh` sends a signed `space.session.started` webhook and a few ingest events, so the dashboard has data without Webfuse. `BASE_URL` selects the target: `http://localhost:8080` (default, `go run`) or `http://localhost:8380` (the local stack with the gateway, `GATEWAY.md`).
