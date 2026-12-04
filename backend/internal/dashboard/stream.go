package dashboard

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2/sse"

	"github.com/mdijkstra-oss/nosey/backend/internal/event"
)

// Live updates (BACKEND.md): each stream polls the database. It needs no
// connection between instances and no state outside the request.
const (
	PollInterval = time.Second
	// PingInterval keeps proxies from closing an idle stream.
	PingInterval = 15 * time.Second
	// StreamPage is the number of rows per stream query.
	StreamPage = 500
)

func (h *Handler) stream(ctx context.Context, q *StreamQuery, send sse.Sender) {
	events := newCursor(q.start())
	sessions, err := h.sessionCursor(ctx)
	if err == nil {
		err = h.sendChanges(ctx, send, q.EventFilter, events, sessions)
	}

	poll := time.NewTicker(h.cfg.Poll)
	defer poll.Stop()
	ping := time.NewTicker(h.cfg.Ping)
	defer ping.Stop()
	for err == nil {
		select {
		case <-ctx.Done():
			return
		case <-h.cfg.Shutdown:
			return
		case <-ping.C:
			err = send.Comment("ping")
		case <-poll.C:
			err = h.sendChanges(ctx, send, q.EventFilter, events, sessions)
		}
	}
	if ctx.Err() == nil {
		h.log.WarnContext(ctx, "stream ended", slog.String("error", err.Error()))
	}
}

// sessionCursor starts after the session changes the client loaded with GET
// /v1/sessions. They count as sent, so a change that commits late below them
// still goes out.
func (h *Handler) sessionCursor(ctx context.Context) (*cursor, error) {
	latest, err := h.store.LatestSessionChanges(ctx, ResumeOverlap)
	c := newCursor(0)
	for _, s := range latest {
		c.take(s.SessionID, s.ChangeSeq)
	}
	return c, err
}

// sendChanges sends the event rows that match the filters and every session
// change, each one once.
func (h *Handler) sendChanges(ctx context.Context, send sse.Sender, f EventFilter, events, sessions *cursor) error {
	err := sendNew(events, h.cfg.Page,
		func(after int64, limit int) ([]event.AuditEvent, error) {
			return h.store.EventsAfter(ctx, f, after, limit)
		},
		func(e event.AuditEvent) (string, int64) { return e.ID, e.Seq },
		func(e event.AuditEvent) error {
			return send(sse.Message{IDString: strconv.FormatInt(e.Seq, 10), Data: e})
		})
	if err != nil {
		return err
	}
	// A session message has no id, so Last-Event-ID stays the seq of the last event.
	return sendNew(sessions, h.cfg.Page,
		func(after int64, limit int) ([]Session, error) { return h.store.SessionChangesAfter(ctx, after, limit) },
		func(s Session) (string, int64) { return s.SessionID, s.ChangeSeq },
		func(s Session) error { return send(sse.Message{Data: s}) })
}
