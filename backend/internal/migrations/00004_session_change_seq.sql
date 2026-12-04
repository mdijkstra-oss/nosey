-- +goose Up
-- The stream position of a session (BACKEND.md, Live updates). The webhook
-- draws a new value when it ends a session. Existing rows get values in any order.
CREATE SEQUENCE sessions_change_seq;
ALTER TABLE sessions ADD COLUMN change_seq bigint NOT NULL DEFAULT nextval('sessions_change_seq');
ALTER SEQUENCE sessions_change_seq OWNED BY sessions.change_seq;
CREATE UNIQUE INDEX sessions_by_change_seq ON sessions (change_seq);

-- +goose Down
ALTER TABLE sessions DROP COLUMN change_seq;
