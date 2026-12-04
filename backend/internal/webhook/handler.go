package webhook

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxBodyBytes caps the raw body and, separately, the gunzipped body, so a
// small gzip bomb cannot expand without bound.
const MaxBodyBytes = 1 << 20

var gzipMagic = []byte{0x1f, 0x8b}

// Handler serves POST /webhooks/webfuse. Webfuse counts a delivery as failed
// without a 2xx within 5 seconds, so it verifies, stores and returns, nothing more.
type Handler struct {
	secret []byte
	store  Store
	record RecordFunc
	now    func() time.Time
	log    *slog.Logger
}

// New serves the webhook on the app role pool. record stores client log entries.
func New(pool *pgxpool.Pool, record RecordFunc, secret []byte, log *slog.Logger) *Handler {
	return newHandler(&pgStore{pool: pool}, record, secret, time.Now, log)
}

func newHandler(store Store, record RecordFunc, secret []byte, now func() time.Time, log *slog.Logger) *Handler {
	return &Handler{secret: secret, store: store, record: record, now: now, log: log}
}

// deliveryInput keeps the body raw: the signature covers the exact bytes.
type deliveryInput struct {
	Signature string `header:"webhook-signature"`
	RawBody   []byte
}

func (h *Handler) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "post-webhook",
		Method:        http.MethodPost,
		Path:          "/webhooks/webfuse",
		DefaultStatus: http.StatusOK,
		MaxBodyBytes:  MaxBodyBytes,
	}, h.receive)
}

// receive is the transport side: gunzip, signature, decode. accept gets the
// verified envelope. A signed body that does not decode gets 200: Webfuse
// retries every non-2xx, and a retry of the same body cannot succeed
// (BACKEND.md, Webhooks).
func (h *Handler) receive(ctx context.Context, in *deliveryInput) (*struct{}, error) {
	plain, err := gunzipIfNeeded(in.RawBody)
	if err != nil {
		return nil, huma.Error400BadRequest("body is not valid gzip or is too large")
	}
	if !Verify(h.secret, in.Signature, plain) {
		h.log.WarnContext(ctx, "webhook signature mismatch", slog.Int("header_length", len(in.Signature)))
		return nil, huma.Error401Unauthorized("bad signature")
	}
	var env Envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		h.log.WarnContext(ctx, "webhook dropped: body does not decode", slog.String("error", err.Error()))
		return nil, nil
	}
	if err := h.accept(ctx, env); errors.Is(err, errRetryLater) {
		return nil, huma.Error503ServiceUnavailable(err.Error())
	} else if err != nil {
		return nil, err
	}
	return nil, nil
}

func gunzipIfNeeded(raw []byte) ([]byte, error) {
	if !bytes.HasPrefix(raw, gzipMagic) {
		return raw, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	plain, err := io.ReadAll(io.LimitReader(zr, MaxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(plain) > MaxBodyBytes {
		return nil, errors.New("gunzipped body too large")
	}
	return plain, nil
}
