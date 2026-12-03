-- +goose Up
-- The stream resume key (BACKEND.md, Live updates). Identity, not serial: an
-- INSERT then needs no USAGE grant on the sequence.
ALTER TABLE audit_events ADD COLUMN seq bigint GENERATED ALWAYS AS IDENTITY;
CREATE UNIQUE INDEX audit_events_by_seq ON audit_events (seq);

-- +goose Down
DROP INDEX audit_events_by_seq;
ALTER TABLE audit_events DROP COLUMN seq;
