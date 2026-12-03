package pgtest_test

import (
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
	"github.com/mdijkstra-oss/nosey/backend/internal/platform/pgtest"
)

// The test lives here, not in platform, because platform may not import pgtest (.go-arch-lint.yml).

func withAppName(url, name string) string {
	sep := "?"
	if strings.Contains(url, "?") {
		sep = "&"
	}
	return url + sep + "application_name=" + name
}

func TestListenerRunsOnReconnectAfterALostConnection(t *testing.T) {
	// 📦 Given a listener with an onReconnect hook, on a connection the owner role can terminate
	db := pgtest.Open(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	name := pgtest.UniqueID("listener-")
	var calls atomic.Int32
	again := make(chan struct{}, 1)
	l := platform.NewListener(withAppName(db.OwnerURL, name), map[string]platform.NotifyFunc{
		"nosey_listener_test": func(context.Context, string) {},
	}, platform.NewLogger(io.Discard)).OnReconnect(func() {
		calls.Add(1)
		select {
		case again <- struct{}{}:
		default:
		}
	})
	go l.Run(ctx)
	<-l.Ready()

	// ⚡ When its connection is terminated
	atFirstConnect := calls.Load()
	db.MustExec(t, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE application_name = $1", name)
	reconnected := false
	select {
	case <-again:
		reconnected = true
	case <-time.After(10 * time.Second):
	}

	// ✅ Then the hook did not run at the first connect, and runs once LISTEN is in place again
	if atFirstConnect != 0 || !reconnected {
		t.Errorf("calls at first connect %d, reconnected %v", atFirstConnect, reconnected)
	}
}
