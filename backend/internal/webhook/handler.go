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

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxBodyBytes caps the raw body and, separately, the gunzipped body, so a
// small gzip bomb cannot expand without bound.
const MaxBodyBytes = 1 << 20

var gzipMagic = []byte{0x1f, 0x8b}

// Store persists a verified delivery.
type Store interface {
	// Apply stores d once. applied is false for a repeat of the same sequence id.
	Apply(ctx context.Context, d Delivery) (applied bool, err error)
}

// Handler serves POST /webhooks/webfuse. Webfuse counts a delivery as failed
// without a 2xx within 5 seconds, so it verifies, stores and returns, nothing more.
type Handler struct {
	secret []byte
	store  Store
	log    *slog.Logger
}

// New serves the webhook on the app role pool.
func New(pool *pgxpool.Pool, secret []byte, log *slog.Logger) *Handler {
	return newHandler(&pgStore{pool: pool}, secret, log)
}

func newHandler(store Store, secret []byte, log *slog.Logger) *Handler {
	return &Handler{secret: secret, store: store, log: log}
}

// deliveryInput keeps the body raw: the signature covers the exact bytes.
type deliveryInput struct {
	Signature string `header:"webhook-signature"`
	RawBody   []byte
}

func (h *Handler) Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID:   "receive-webfuse-webhook",
		Method:        http.MethodPost,
		Path:          "/webhooks/webfuse",
		DefaultStatus: http.StatusOK,
		MaxBodyBytes:  MaxBodyBytes,
	}, h.receive)
}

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
		return nil, huma.Error400BadRequest("body is not JSON")
	}
	log := h.log.With(slog.String("category", env.Category), slog.String("sequence_id", string(env.SequenceID)))
	if env.Category != CategorySessionStarted && env.Category != CategorySessionEnded {
		log.InfoContext(ctx, "webhook ignored")
		return nil, nil
	}

	d, err := env.delivery()
	if err != nil {
		log.WarnContext(ctx, "webhook incomplete", slog.String("error", err.Error()))
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	applied, err := h.store.Apply(ctx, d)
	if err != nil {
		log.ErrorContext(ctx, "webhook store", slog.String("error", err.Error()))
		return nil, huma.Error500InternalServerError("internal error")
	}
	log.InfoContext(ctx, "webhook accepted", slog.Bool("repeat", !applied))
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
