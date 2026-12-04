package dashboard

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2/sse"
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

// ResumeOverlap is how many seq values below the newest one a stream reads
// again. Concurrent writes draw seq in one order and can commit in another, so
// a row below the newest seq can commit after the stream read past it.
const ResumeOverlap = 200

func (a *API) stream(ctx context.Context, q *StreamQuery, send sse.Sender) {
	events := newCursor(q.start())
	sessions, err := a.sessionCursor(ctx)
	if err == nil {
		err = a.sendChanges(ctx, send, q.EventFilter, events, sessions)
	}

	poll := time.NewTicker(a.cfg.Poll)
	defer poll.Stop()
	ping := time.NewTicker(a.cfg.Ping)
	defer ping.Stop()
	for err == nil {
		select {
		case <-ctx.Done():
			return
		case <-a.cfg.Shutdown:
			return
		case <-ping.C:
			err = send.Comment("ping")
		case <-poll.C:
			err = a.sendChanges(ctx, send, q.EventFilter, events, sessions)
		}
	}
	if ctx.Err() == nil {
		a.log.WarnContext(ctx, "stream ended", slog.String("error", err.Error()))
	}
}

// sessionCursor starts after the session changes the client loaded with GET
// /v1/sessions. They count as sent, so a change that commits late below them
// still goes out.
func (a *API) sessionCursor(ctx context.Context) (*cursor, error) {
	latest, err := a.store.LatestSessionChanges(ctx, ResumeOverlap)
	c := newCursor(0)
	for _, s := range latest {
		c.take(s.SessionID, s.ChangeSeq)
	}
	return c, err
}

// sendChanges sends the event rows that match the filters and every session
// change, each one once.
func (a *API) sendChanges(ctx context.Context, send sse.Sender, f EventFilter, events, sessions *cursor) error {
	err := sendNew(events, a.cfg.Page,
		func(after int64, limit int) ([]Event, error) { return a.store.EventsAfter(ctx, f, after, limit) },
		func(e Event) (string, int64) { return e.ID, e.Seq },
		func(e Event) error { return send(sse.Message{IDString: strconv.FormatInt(e.Seq, 10), Data: e}) })
	if err != nil {
		return err
	}
	// A session message has no id, so Last-Event-ID stays the seq of the last event.
	return sendNew(sessions, a.cfg.Page,
		func(after int64, limit int) ([]Session, error) { return a.store.SessionChangesAfter(ctx, after, limit) },
		func(s Session) (string, int64) { return s.SessionID, s.ChangeSeq },
		func(s Session) error { return send(sse.Message{Data: s}) })
}

// sendNew reads the rows from the start of the cursor window, page by page in
// seq order, and sends the ones the stream has not sent yet.
func sendNew[T any](c *cursor, page int, read func(after int64, limit int) ([]T, error), key func(T) (string, int64), send func(T) error) error {
	after := c.from()
	for {
		rows, err := read(after, page)
		if err != nil {
			return err
		}
		for _, row := range rows {
			id, seq := key(row)
			after = seq
			if !c.take(id, seq) {
				continue
			}
			if err := send(row); err != nil {
				return err
			}
		}
		if len(rows) < page {
			c.forget()
			return nil
		}
	}
}

// cursor is the stream position in one table: the newest seq sent, and the
// rows sent inside the overlap window with the seq they were sent at.
type cursor struct {
	newest int64
	sent   map[string]int64
}

func newCursor(newest int64) *cursor {
	return &cursor{newest: newest, sent: map[string]int64{}}
}

func (c *cursor) from() int64 { return max(c.newest-ResumeOverlap, 0) }

// take records the row and reports if the stream has not sent it at this seq.
// A session gets a new seq at each change, so its key comes back once per change.
func (c *cursor) take(id string, seq int64) bool {
	if c.sent[id] == seq {
		return false
	}
	c.sent[id] = seq
	c.newest = max(c.newest, seq)
	return true
}

// forget drops the rows below the window: no read returns them again.
func (c *cursor) forget() {
	from := c.from()
	for id, seq := range c.sent {
		if seq <= from {
			delete(c.sent, id)
		}
	}
}
