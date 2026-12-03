# Backend architecture

Go module in `/backend`. Cross-part decisions (stack, wire contract, audit log, testing) are in `ARCHITECTURE.md`.

## Vertical slices

- One package per feature under `internal/`. Each slice holds its own handlers, storage and types.
- Shared infrastructure (database, HTTP, configuration) lives in `internal/platform`.
- A slice can import `platform`. `platform` never imports a slice. A slice does not import another slice.

## Secrets

| Secret | Created by | Direction | Use |
|---|---|---|---|
| `WEBFUSE_WEBHOOK_SECRET` | Webfuse (Space settings → API) | Webfuse → backend | Webfuse signs each webhook with HMAC-SHA256. The backend checks the signature. |
| `WEBFUSE_SPACE_KEY` (`rk_…`) | Webfuse (Space settings → API) | backend → Webfuse | `Authorization: Token rk_…` on Webfuse REST calls. |

Webfuse creates both secrets. The backend keeps copies. The extension holds no secret.

## Endpoints

| Method and path | Caller | Auth | Response |
|---|---|---|---|
| `POST /webhooks/webfuse` | Webfuse | HMAC signature in `webhook-signature` | `2xx` |
| `POST /v1/events` | extension background | live session id in `X-Session-Id` | `201` |
| `GET /v1/sessions` | dashboard | dashboard auth | page of sessions, next cursor |
| `GET /v1/events` | dashboard | dashboard auth | page of events, next cursor |
| `GET /v1/events/stream` | dashboard | dashboard auth | SSE stream of new events |

## Webhooks

- One URL receives all categories. The envelope holds `category`, `created_at`, `data` and `sequence_id`.
- Handled categories: `space.session.started`, `space.session.ended`.
- Webfuse sends the body gzipped. It retries failed deliveries for up to 7 days and disables the webhook after 300 failures.
- Webfuse counts a delivery as failed when no `2xx` arrives within 5 seconds. The handler verifies, stores and returns.
- The handler is idempotent. It stores each `sequence_id` and ignores a repeat.
- The Webfuse docs do not state the exact signed bytes or the signature encoding. The signature check is written against a captured real delivery, and that delivery becomes a test fixture.

## Session authentication

The session id is the credential. The backend accepts an ingest request only for a session it learned about from a signed `space.session.started` webhook and that has not ended.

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
    B->>D: session live?
    B->>B: rate limit per session, validate body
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
- The backend accepts the request only when the session exists (from a signed webhook) and has not ended. Otherwise it returns `401`.
- The webhook can arrive after the first event. The background retries a `401` with backoff for a short window after session start.
- The backend rate-limits ingest per session.
- The backend validates every body. Unknown fields fail.
- CORS allows only the Webfuse extension origin. This blocks other websites. It does not block other clients.
- The Space is a Solo Space: one participant per session. So the session id also identifies the person.
- Trust boundary: anyone who knows a live session id can write events to that session. Everyone inside the session has the id.

## Database schema

PostgreSQL 17 (the newest version Scaleway Managed Database offers).

```sql
CREATE TABLE sessions (
    session_id  text        PRIMARY KEY,
    space_id    text        NOT NULL,
    started_at  timestamptz NOT NULL,
    ended_at    timestamptz
);

CREATE INDEX sessions_by_start_time      ON sessions (started_at DESC, session_id DESC);
CREATE INDEX open_sessions_by_start_time ON sessions (started_at DESC, session_id DESC) WHERE ended_at IS NULL;

CREATE TABLE audit_events (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id       text        NOT NULL REFERENCES sessions (session_id),
    client_event_id  uuid        NOT NULL,
    kind             text        NOT NULL CHECK (kind IN ('form_submitted', 'sensitive_url_visited')),
    occurred_at      timestamptz NOT NULL,
    received_at      timestamptz NOT NULL DEFAULT now(),
    url              text        NOT NULL,
    payload          jsonb       NOT NULL,
    UNIQUE (session_id, client_event_id)
);

CREATE INDEX audit_events_by_time            ON audit_events (occurred_at DESC, id DESC);
CREATE INDEX audit_events_by_session_and_time ON audit_events (session_id, occurred_at, id);
```

| Table | Written by | Writes |
|---|---|---|
| `sessions` | `webhook` | `started`: `INSERT … ON CONFLICT (session_id) DO NOTHING`. `ended`: `INSERT … ON CONFLICT (session_id) DO UPDATE SET ended_at = EXCLUDED.ended_at WHERE sessions.ended_at IS NULL`. The `ended` payload holds `session_id`, `space_id`, `started_at` and `end_time`, so it can create the row. Repeats and any delivery order end in the same state. |
| `audit_events` | `ingest` | `INSERT … ON CONFLICT (session_id, client_event_id) DO NOTHING`. A retried or replayed request stores nothing new. `DO NOTHING` needs only the `INSERT` grant, so the grants in `ARCHITECTURE.md` (Audit log) still apply. |

- `session_id` and `space_id` are `text`, because the Webfuse docs do not state the id format.
- `client_event_id` is the event `id` the extension creates with `crypto.randomUUID()`.
- `occurred_at` is the event time from the client. `received_at` is the server time.
- `payload` holds the validated event body. The columns hold the fields that queries filter on.

## Log queries

The dashboard reads sessions and events like a log viewer. The backend serves filtered pages. Replay runs in the browser from the events it loaded.

- `GET /v1/sessions` filters: `status` (`live`, `ended`), time range.
- `GET /v1/events` filters: `session_id`, `kind`, time range, URL.
- Both return newest first. The client scrolls to load older pages.
- Pagination is keyset (cursor), not offset. The cursor encodes the `(occurred_at, id)` of the last row. The next query is `WHERE (occurred_at, id) < (cursor) ORDER BY occurred_at DESC, id DESC LIMIT n`.
  - An offset query reads and discards every skipped row, so it gets slower with depth. A keyset query starts at the index position, so each page costs the same.
  - New rows do not shift the pages, so the client sees no duplicates while it scrolls.
- The cursor is opaque to the client (base64 of the key). The client sends it back unchanged.
- `occurred_at` is the event time from the client. `id` is a UUID v4 (`gen_random_uuid()`). It only breaks ties, so it needs no order.
- Indexes: `(occurred_at DESC, id DESC)` and `(session_id, occurred_at, id)`.
- A late event (older `occurred_at`, inserted later) appears in its time slot on the next query: a refresh or a scroll.
- Replay: the client loads all events of one session and plays them in order at the pace of their `occurred_at` values.

## Live updates (SSE)

The dashboard gets new events over Server-Sent Events. Older pages stay on REST.

- `GET /v1/events/stream` takes the same filters as `GET /v1/events`.
- Each SSE message has `id: <cursor of the row>` and `data: <event JSON>`. The payload uses the same schema as the REST response.
- On reconnect, the browser sends the last `id` as `Last-Event-ID`. The backend runs the keyset query in the other direction (`> cursor`), sends those rows, then continues live.
- Fan-out: after an insert, the writing slice runs `NOTIFY` with the row key only (Postgres caps a payload at 8000 bytes). Each backend instance holds one `LISTEN` connection, reads the row and pushes it to the matching open streams. This works with more than one instance.
- Each stream is one goroutine. It flushes with `http.ResponseController`, and it clears the write deadline for its own response, so the server `WriteTimeout` still applies to normal requests.
- The stream sends a comment line (`: ping`) every 15 seconds, so proxies do not close an idle connection.
- While connected, the stream misses no rows: Postgres delivers `NOTIFY` at commit. After a reconnect, a row that committed late can be missing from the stream. The database holds it, and the next refresh or scroll shows it.

## Import rules (`backend/.go-arch-lint.yml`)

```yaml
version: 3
workdir: .

allow:
  depOnAnyVendor: true

components:
  platform:     { in: internal/platform/** }
  webhook:      { in: internal/webhook/** }
  ingest:       { in: internal/ingest/** }
  logs:         { in: internal/logs/** }
  app:          { in: cmd/** }

deps:
  webhook:      { mayDependOn: [platform] }
  ingest:       { mayDependOn: [platform] }
  logs:         { mayDependOn: [platform] }
  app:          { mayDependOn: [platform, webhook, ingest, logs] }
```

- A slice can import `platform` only. Slices cannot import each other.
- `platform` has no `deps` entry, so it cannot import any component.
- Only `cmd/` (the composition root) imports slices. It wires them together.
- A slice that needs a capability from another slice declares a small interface. `cmd/server` injects the implementation.
