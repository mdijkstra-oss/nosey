package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

// PingInterval keeps proxies from closing an idle stream (BACKEND.md, Live updates).
const PingInterval = 15 * time.Second

// ResumeOverlap is how many seq values before the cursor a stream start reads
// again. Concurrent inserts draw seq in one order and can commit in another, so
// a row below the cursor can commit after the client saw the cursor. The client
// drops the rows it already holds by id.
const ResumeOverlap = 200

// API serves the dashboard routes. Basic auth is applied by the caller.
type API struct {
	store Store
	hub   *Hub
	log   *slog.Logger
	ping  time.Duration
	page  int
}

func NewAPI(store Store, hub *Hub, log *slog.Logger) *API {
	return &API{store: store, hub: hub, log: log, ping: PingInterval, page: BacklogPage}
}

// WithPing returns a copy with another ping interval; tests use it.
func (a *API) WithPing(d time.Duration) *API {
	c := *a
	c.ping = d
	return &c
}

// WithBacklogPage returns a copy with another backlog page size; tests use it.
func (a *API) WithBacklogPage(n int) *API {
	c := *a
	c.page = n
	return &c
}

func (a *API) Sessions(w http.ResponseWriter, r *http.Request) {
	q, err := ParseSessionQuery(r.URL.Query())
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	page, err := a.store.Sessions(r.Context(), q)
	if err != nil {
		a.fail(r.Context(), w, "list sessions", err)
		return
	}
	if page.Items == nil {
		page.Items = []Session{}
	}
	platform.WriteJSON(w, http.StatusOK, page)
}

func (a *API) Events(w http.ResponseWriter, r *http.Request) {
	q, err := ParseEventQuery(r.URL.Query())
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	page, err := a.store.Events(r.Context(), q)
	if err != nil {
		a.fail(r.Context(), w, "list events", err)
		return
	}
	if page.Items == nil {
		page.Items = []Event{}
	}
	platform.WriteJSON(w, http.StatusOK, page)
}

func (a *API) Facets(w http.ResponseWriter, r *http.Request) {
	f, err := ParseEventFilter(r.URL.Query())
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	facets, err := a.store.Facets(r.Context(), f)
	if err != nil {
		a.fail(r.Context(), w, "facets", err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, facets)
}

// Stream serves GET /v1/events/stream. It subscribes before it reads the
// backlog, so a row that commits in between is not lost. The seen set drops
// the copy that then arrives twice.
func (a *API) Stream(w http.ResponseWriter, r *http.Request) {
	f, err := ParseEventFilter(r.URL.Query())
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_query")
		return
	}
	start := r.Header.Get("Last-Event-ID")
	if start == "" {
		start = r.URL.Query().Get("after")
	}
	var from *int64
	if start != "" {
		seq, err := DecodeSeqCursor(start)
		if err != nil {
			platform.WriteError(w, http.StatusBadRequest, "invalid_query")
			return
		}
		from = &seq
	}

	// Streams outlive the server ReadTimeout and WriteTimeout; clear them for
	// this connection only. A read deadline left in place would cancel the
	// request context once it passes.
	rc := http.NewResponseController(w)
	for _, clear := range []func(time.Time) error{rc.SetReadDeadline, rc.SetWriteDeadline} {
		if err := clear(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			a.fail(r.Context(), w, "stream deadline", err)
			return
		}
	}

	sub := a.hub.Subscribe(f)
	defer a.hub.Unsubscribe(sub)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	seen := map[string]struct{}{}
	if from != nil {
		if !a.sendBacklog(r.Context(), w, rc, f, max(*from-ResumeOverlap, 0), seen) {
			return
		}
	}
	if rc.Flush() != nil {
		return
	}

	ping := time.NewTicker(a.ping)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.Dropped():
			return
		case <-ping.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case msg := <-sub.Messages():
			if _, dup := seen[msg.eventID]; dup && msg.eventID != "" {
				continue
			}
			if writeMessage(w, msg) != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

// sendBacklog sends the rows after the given seq page by page until a page
// comes back short. Live messages wait in the subscription buffer meanwhile.
func (a *API) sendBacklog(ctx context.Context, w io.Writer, rc *http.ResponseController, f EventFilter, after int64, seen map[string]struct{}) bool {
	for {
		rows, err := a.store.EventsAfter(ctx, f, after, a.page)
		if err != nil {
			a.log.ErrorContext(ctx, "stream backlog", slog.String("error", err.Error()))
			return false
		}
		for _, e := range rows {
			msg, err := eventMessage(e)
			if err != nil || writeMessage(w, msg) != nil {
				return false
			}
			seen[e.ID] = struct{}{}
			after = e.Seq
		}
		if rc.Flush() != nil {
			return false
		}
		if len(rows) < a.page {
			return true
		}
	}
}

func eventMessage(e Event) (Message, error) {
	data, err := json.Marshal(e)
	if err != nil {
		return Message{}, err
	}
	return Message{Event: "audit_event", ID: SeqCursor(e.Seq), Data: data, eventID: e.ID}, nil
}

func writeMessage(w io.Writer, m Message) error {
	var err error
	if m.ID != "" {
		_, err = fmt.Fprintf(w, "event: %s\nid: %s\ndata: %s\n\n", m.Event, m.ID, m.Data)
	} else {
		_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.Event, m.Data)
	}
	return err
}

func (a *API) fail(ctx context.Context, w http.ResponseWriter, what string, err error) {
	a.log.ErrorContext(ctx, what, slog.String("error", err.Error()))
	platform.WriteError(w, http.StatusInternalServerError, "internal")
}
