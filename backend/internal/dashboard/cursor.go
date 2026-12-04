package dashboard

// ResumeOverlap is how many seq values below the newest one a stream reads
// again. Concurrent writes draw seq in one order and can commit in another, so
// a row below the newest seq can commit after the stream read past it.
const ResumeOverlap = 200

// sendNew reads the rows from the start of the cursor window, page by page in
// seq order, and sends the ones the stream has not sent yet. head is the
// newest seq of the table, read before the rows: the cursor moves to it, also
// when the filters of the stream skipped every row below it. Without that, a
// stream that matches few rows reads a longer part of the table at each poll.
func sendNew[T any](c *cursor, head int64, page int, read func(after int64, limit int) ([]T, error), key func(T) (string, int64), send func(T) error) error {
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
			c.newest = max(c.newest, head)
			c.forget()
			return nil
		}
	}
}

// cursor is the stream position in one table: the newest seq read, and the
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
