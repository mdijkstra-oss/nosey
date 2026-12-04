-- +goose Up
-- Page cursors are the seq of the last row (BACKEND.md, Log queries).
-- Existing sessions get their seq in start order. New ones draw from the identity.
ALTER TABLE sessions ADD COLUMN seq bigint;
UPDATE sessions SET seq = ordered.n
FROM (SELECT session_id, row_number() OVER (ORDER BY started_at, session_id) AS n FROM sessions) AS ordered
WHERE sessions.session_id = ordered.session_id;
ALTER TABLE sessions ALTER COLUMN seq SET NOT NULL;
ALTER TABLE sessions ALTER COLUMN seq ADD GENERATED ALWAYS AS IDENTITY;
SELECT setval(pg_get_serial_sequence('sessions', 'seq'), coalesce(max(seq), 0) + 1, false) FROM sessions;
CREATE UNIQUE INDEX sessions_by_seq ON sessions (seq);
DROP INDEX sessions_by_start_time;
DROP INDEX open_sessions_by_start_time;

CREATE INDEX audit_events_by_session_and_seq ON audit_events (session_id, seq);
DROP INDEX audit_events_by_time;
DROP INDEX audit_events_by_session_and_time;

-- +goose Down
CREATE INDEX audit_events_by_time             ON audit_events (occurred_at DESC, id DESC);
CREATE INDEX audit_events_by_session_and_time ON audit_events (session_id, occurred_at, id);
DROP INDEX audit_events_by_session_and_seq;

CREATE INDEX sessions_by_start_time      ON sessions (started_at DESC, session_id DESC);
CREATE INDEX open_sessions_by_start_time ON sessions (started_at DESC, session_id DESC) WHERE ended_at IS NULL;
DROP INDEX sessions_by_seq;
ALTER TABLE sessions DROP COLUMN seq;
