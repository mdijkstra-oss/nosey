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

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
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

func NewHandler(secret []byte, store Store, log *slog.Logger) *Handler {
	return &Handler{secret: secret, store: store, log: log}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		platform.WriteError(w, http.StatusRequestEntityTooLarge, "body_too_large")
		return
	}
	plain, err := gunzipIfNeeded(raw)
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body")
		return
	}

	header := r.Header.Get("webhook-signature")
	variant, ok := Verify(h.secret, header, raw, plain)
	if !ok {
		h.log.Warn("webhook signature mismatch",
			slog.Any("variants", Variants()),
			slog.Int("header_length", len(header)),
		)
		platform.WriteError(w, http.StatusUnauthorized, "bad_signature")
		return
	}

	var env Envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	log := h.log.With(
		slog.String("category", env.Category),
		slog.String("sequence_id", string(env.SequenceID)),
		slog.String("signature_variant", variant),
	)
	if env.Category != CategorySessionStarted && env.Category != CategorySessionEnded {
		log.Info("webhook ignored")
		w.WriteHeader(http.StatusOK)
		return
	}

	d, err := env.delivery()
	if err != nil {
		log.Warn("webhook incomplete", slog.String("error", err.Error()))
		platform.WriteError(w, http.StatusBadRequest, "invalid_body")
		return
	}
	applied, err := h.store.Apply(r.Context(), d)
	if err != nil {
		log.Error("webhook store", slog.String("error", err.Error()))
		platform.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	log.Info("webhook accepted", slog.Bool("repeat", !applied))
	w.WriteHeader(http.StatusOK)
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
