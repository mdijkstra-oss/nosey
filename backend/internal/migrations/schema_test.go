package migrations_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mdijkstra-oss/nosey/backend/internal/migrations"
	"github.com/mdijkstra-oss/nosey/backend/internal/pgtest"
)

// These tests hold the audit log rules of AGENTS.md (Audit log) against a real Postgres.

const insufficientPrivilege = "42501"

func TestMigrationRunsTwiceCleanly(t *testing.T) {
	// 📦 Given a database that is already migrated
	db := pgtest.Open(t)
	ctx := context.Background()

	// ⚡ When the migration runs two more times
	first := migrations.Run(ctx, db.OwnerURL, slog.New(slog.DiscardHandler))
	second := migrations.Run(ctx, db.OwnerURL, slog.New(slog.DiscardHandler))

	// ✅ Then both runs succeed
	if first != nil || second != nil {
		t.Fatalf("first: %v, second: %v", first, second)
	}
}

func TestAppRoleCannotChangeTheAuditLog(t *testing.T) {
	statements := []string{
		"UPDATE audit_events SET kind = kind",
		"DELETE FROM audit_events",
		"TRUNCATE audit_events",
		"UPDATE webhook_deliveries SET sequence_id = sequence_id",
		"DELETE FROM webhook_deliveries",
		"TRUNCATE webhook_deliveries",
		"UPDATE sessions SET space_id = space_id",
		"DELETE FROM sessions",
		"TRUNCATE sessions",
	}
	for _, stmt := range statements {
		t.Run(stmt, func(t *testing.T) {
			// 📦 Given a transaction as the app role that is always rolled back
			db := pgtest.Open(t)
			ctx := context.Background()
			tx := mustBegin(t, db)
			defer func() { _ = tx.Rollback(ctx) }()

			// ⚡ When the app role runs the statement
			_, err := tx.Exec(ctx, stmt)
			var pgErr *pgconn.PgError
			isPgErr := errors.As(err, &pgErr)

			// ✅ Then Postgres refuses it with a permission error
			if !isPgErr || pgErr.Code != insufficientPrivilege {
				t.Fatalf("err = %v, want SQLSTATE %s", err, insufficientPrivilege)
			}
		})
	}
}

func TestAppRoleCanSetEndedAt(t *testing.T) {
	// 📦 Given a transaction as the app role that is always rolled back
	db := pgtest.Open(t)
	ctx := context.Background()
	tx := mustBegin(t, db)
	defer func() { _ = tx.Rollback(ctx) }()

	// ⚡ When it updates the one column it is granted
	_, err := tx.Exec(ctx, "UPDATE sessions SET ended_at = ended_at WHERE false")

	// ✅ Then Postgres allows it
	if err != nil {
		t.Fatalf("update ended_at: %v", err)
	}
}

func TestAppRoleHasNoGrantOnTheSeqSequences(t *testing.T) {
	for _, sequence := range []string{"audit_events_seq_seq", "sessions_seq_seq"} {
		t.Run(sequence, func(t *testing.T) {
			// 📦 Given the migrated identity sequence
			db := pgtest.Open(t)

			// ⚡ When the privileges of nosey_app on it are read
			var usage, update bool
			err := db.Owner.QueryRow(context.Background(),
				"SELECT has_sequence_privilege('nosey_app', $1, 'USAGE'), has_sequence_privilege('nosey_app', $1, 'UPDATE')",
				sequence).Scan(&usage, &update)

			// ✅ Then it has none: an identity INSERT does not need them
			if err != nil || usage || update {
				t.Errorf("usage %v, update %v, err %v", usage, update, err)
			}
		})
	}
}

func TestAppRoleInsertsASessionWithItsSeq(t *testing.T) {
	// 📦 Given a transaction as the app role that is always rolled back
	db := pgtest.Open(t)
	ctx := context.Background()
	tx := mustBegin(t, db)
	defer func() { _ = tx.Rollback(ctx) }()

	// ⚡ When it inserts a session without a seq
	var seq int64
	err := tx.QueryRow(ctx, "INSERT INTO sessions (session_id, space_id, started_at) VALUES ($1, '23', now()) RETURNING seq",
		pgtest.UniqueID("s-seq-")).Scan(&seq)

	// ✅ Then Postgres draws the seq from the identity
	if err != nil || seq < 1 {
		t.Fatalf("seq %d, err %v", seq, err)
	}
}

func TestAppRoleOwnsNoTable(t *testing.T) {
	// 📦 Given the migrated tables
	db := pgtest.Open(t)

	// ⚡ When their owners are read
	rows, err := db.Owner.Query(context.Background(),
		`SELECT tablename, tableowner FROM pg_tables
		 WHERE schemaname = 'public' AND tablename IN ('sessions', 'webhook_deliveries', 'audit_events')`)
	owners := map[string]string{}
	if err == nil {
		var name, owner string
		_, err = pgx.ForEachRow(rows, []any{&name, &owner}, func() error {
			owners[name] = owner
			return nil
		})
	}

	// ✅ Then all three exist and none is owned by nosey_app
	if err != nil {
		t.Fatalf("query owners: %v", err)
	}
	if len(owners) != 3 {
		t.Fatalf("tables found: %v", owners)
	}
	for table, owner := range owners {
		if owner == "nosey_app" {
			t.Errorf("%s is owned by nosey_app", table)
		}
	}
}

func mustBegin(t *testing.T, db *pgtest.DB) pgx.Tx {
	t.Helper()
	tx, err := db.App.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	return tx
}
