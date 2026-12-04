package dashboard

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgxlisten"
)

// The NOTIFY channels. The payload is the row key only, because Postgres caps a payload at 8000 bytes.
const (
	EventsChannel   = "nosey_events"
	SessionsChannel = "nosey_sessions"
)

// ReconnectDelay is the wait before the LISTEN connection tries again.
const ReconnectDelay = 2 * time.Second

// newListener returns the one LISTEN connection of an instance (BACKEND.md,
// Live updates). It uses the settings of the pool, but its own connection
// outside the pool: LISTEN holds a connection for the life of the process.
func newListener(pool *pgxpool.Pool, hub *Hub, log *slog.Logger) *pgxlisten.Listener {
	conn := pool.Config().ConnConfig
	l := &pgxlisten.Listener{
		Connect: func(ctx context.Context) (*pgx.Conn, error) {
			return pgx.ConnectConfig(ctx, conn.Copy())
		},
		LogError: func(ctx context.Context, err error) {
			log.WarnContext(ctx, "listen", slog.String("error", err.Error()))
		},
		ReconnectDelay: ReconnectDelay,
	}
	n := notifications{hub}
	l.Handle(EventsChannel, n)
	l.Handle(SessionsChannel, n)
	return l
}

// notifications maps pgxlisten callbacks to the hub.
type notifications struct{ hub *Hub }

// HandleBacklog runs each time LISTEN is in place, also after a lost
// connection. NOTIFY messages sent while it was down are lost, so every open
// stream is closed.
func (n notifications) HandleBacklog(_ context.Context, channel string, _ *pgx.Conn) error {
	if channel == EventsChannel {
		n.hub.DropAll()
	}
	return nil
}

func (n notifications) HandleNotification(ctx context.Context, msg *pgconn.Notification, _ *pgx.Conn) error {
	switch msg.Channel {
	case EventsChannel:
		n.hub.OnEvent(ctx, msg.Payload)
	case SessionsChannel:
		n.hub.OnSession(ctx, msg.Payload)
	}
	return nil
}
