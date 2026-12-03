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

REVOKE ALL ON sessions, webhook_deliveries, audit_events FROM PUBLIC;
REVOKE ALL ON sessions, webhook_deliveries, audit_events FROM nosey_app;
GRANT SELECT, INSERT              ON sessions           TO nosey_app;
GRANT UPDATE (ended_at)           ON sessions           TO nosey_app;
GRANT SELECT, INSERT              ON webhook_deliveries TO nosey_app;
GRANT SELECT, INSERT              ON audit_events       TO nosey_app;
