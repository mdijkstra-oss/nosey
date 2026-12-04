// Package postgres opens a Postgres pool at start and waits until the database answers.
package postgres

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Scaleway says private network connections "can occasionally fail" and asks
// for retries (BACKEND.md, Migration at start).
const (
	connectBudget = 60 * time.Second
	firstDelay    = time.Second
	maxDelay      = 10 * time.Second
)

// Options bounds what one pool can take from the database. A zero value
// keeps the pgx default: max(4, CPUs) connections and no statement timeout.
type Options struct {
	MaxConns int32
	// StatementTimeout makes Postgres cancel a statement that runs longer.
	StatementTimeout time.Duration
}

// Connect returns a pool once a ping succeeds. It pings with backoff (1 s,
// doubling, at most 10 s) for up to connectBudget, or until ctx ends.
func Connect(ctx context.Context, url string, log *slog.Logger, opts Options) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	if opts.MaxConns > 0 {
		cfg.MaxConns = opts.MaxConns
	}
	if opts.StatementTimeout > 0 {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.FormatInt(opts.StatementTimeout.Milliseconds(), 10)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := wait(ctx, pool, log); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func wait(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	conn := pool.Config().ConnConfig
	_, err := backoff.Retry(ctx,
		func() (struct{}, error) { return struct{}{}, pool.Ping(ctx) },
		backoff.WithBackOff(&backoff.ExponentialBackOff{
			InitialInterval: firstDelay,
			Multiplier:      2,
			MaxInterval:     maxDelay,
		}),
		backoff.WithMaxElapsedTime(connectBudget),
		backoff.WithNotify(func(err error, delay time.Duration) {
			log.Warn("database not ready",
				slog.String("host", conn.Host),
				slog.String("user", conn.User),
				slog.Duration("retry_in", delay),
				slog.String("error", err.Error()))
		}),
	)
	return err
}
