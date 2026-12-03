package platform

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// NotifyFunc handles one NOTIFY payload.
type NotifyFunc func(ctx context.Context, payload string)

// Listener holds the one LISTEN connection of an instance (BACKEND.md, Live
// updates) and hands each notification to the handler of its channel.
// Notifications sent while it reconnects are lost. The onReconnect hook lets
// the owner of the handlers recover, for example by closing its streams.
type Listener struct {
	url      string
	handlers map[string]NotifyFunc
	log      *slog.Logger
	backoff  Backoff

	readyOnce   sync.Once
	ready       chan struct{}
	onReconnect func()
	connected   bool
}

func NewListener(url string, handlers map[string]NotifyFunc, log *slog.Logger) *Listener {
	return &Listener{url: url, handlers: handlers, log: log, backoff: DefaultBackoff, ready: make(chan struct{})}
}

// OnReconnect sets f to run each time LISTEN is in place again after a lost
// connection. Call it before Run.
func (l *Listener) OnReconnect(f func()) *Listener {
	l.onReconnect = f
	return l
}

// Ready is closed once the first LISTEN is in place.
func (l *Listener) Ready() <-chan struct{} { return l.ready }

// Run listens until ctx ends, reconnecting with backoff when the connection drops.
func (l *Listener) Run(ctx context.Context) {
	var delay time.Duration
	for ctx.Err() == nil {
		started := time.Now()
		err := l.listen(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(started) > l.backoff.Max {
			delay = 0
		}
		delay = l.backoff.Next(delay)
		l.log.Warn("listen connection lost", slog.String("error", err.Error()), slog.Duration("retry_in", delay))
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (l *Listener) listen(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, l.url)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))

	for channel := range l.handlers {
		if _, err := conn.Exec(ctx, "LISTEN "+pgx.Identifier{channel}.Sanitize()); err != nil {
			return err
		}
	}
	l.log.Info("listening", slog.Int("channels", len(l.handlers)))
	if l.connected && l.onReconnect != nil {
		l.onReconnect()
	}
	l.connected = true
	l.readyOnce.Do(func() { close(l.ready) })

	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if h, ok := l.handlers[n.Channel]; ok {
			h(ctx, n.Payload)
		}
	}
}
