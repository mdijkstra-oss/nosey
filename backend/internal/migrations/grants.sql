REVOKE ALL ON sessions, webhook_deliveries, audit_events FROM PUBLIC;
REVOKE ALL ON sessions, webhook_deliveries, audit_events FROM nosey_app;
GRANT SELECT, INSERT              ON sessions           TO nosey_app;
GRANT UPDATE (ended_at)           ON sessions           TO nosey_app;
GRANT SELECT, INSERT              ON webhook_deliveries TO nosey_app;
GRANT SELECT, INSERT              ON audit_events       TO nosey_app;
-- The seq identity sequences: an INSERT draws from them without a grant, so nosey_app gets none.
REVOKE ALL ON SEQUENCE audit_events_seq_seq, sessions_seq_seq FROM PUBLIC, nosey_app;
