package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

// Kind is the type of a key event (ARCHITECTURE.md, Events).
type Kind string

const (
	KindNavigation    Kind = "navigation"
	KindFormSubmitted Kind = "form_submitted"
)

// Event is the ingest body (BACKEND.md, Ingest body).
type Event struct {
	ID   string             `json:"id"`
	Kind Kind               `json:"kind"`
	At   platform.Timestamp `json:"at"`
	URL  string             `json:"url"`
	Form *Form              `json:"form,omitempty"`
}

// Form describes a submitted form. It never holds field values.
// Pointers keep "absent" apart from "empty", so a fixture round-trips unchanged.
type Form struct {
	ID         *string `json:"id,omitempty"`
	Name       *string `json:"name,omitempty"`
	Action     *string `json:"action,omitempty"`
	Method     string  `json:"method"`
	FieldCount *int    `json:"field_count"`
}

const (
	maxURLLength  = 2048
	maxFormText   = 256
	maxFieldCount = 500
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ErrInvalid marks a body that decoded but broke a rule.
var ErrInvalid = errors.New("invalid event")

// Decode reads exactly one JSON object with no unknown fields, then validates it.
func Decode(r io.Reader) (Event, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var e Event
	if err := dec.Decode(&e); err != nil {
		return Event{}, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Event{}, fmt.Errorf("%w: data after the JSON object", ErrInvalid)
	}
	if err := e.Validate(); err != nil {
		return Event{}, err
	}
	return e, nil
}

// Validate applies the field rules of BACKEND.md (Ingest body).
func (e Event) Validate() error {
	if !uuidPattern.MatchString(e.ID) {
		return fmt.Errorf("%w: id is not a UUID", ErrInvalid)
	}
	if e.At.IsZero() {
		return fmt.Errorf("%w: at is missing", ErrInvalid)
	}
	if err := validateURL(e.URL, false); err != nil {
		return fmt.Errorf("%w: url: %v", ErrInvalid, err)
	}
	switch e.Kind {
	case KindNavigation:
		if e.Form != nil {
			return fmt.Errorf("%w: navigation does not take form", ErrInvalid)
		}
	case KindFormSubmitted:
		if e.Form == nil {
			return fmt.Errorf("%w: form_submitted needs form", ErrInvalid)
		}
		if err := e.Form.validate(); err != nil {
			return fmt.Errorf("%w: form: %v", ErrInvalid, err)
		}
	default:
		return fmt.Errorf("%w: unknown kind", ErrInvalid)
	}
	return nil
}

func (f Form) validate() error {
	if f.ID != nil && len(*f.ID) > maxFormText {
		return errors.New("id too long")
	}
	if f.Name != nil && len(*f.Name) > maxFormText {
		return errors.New("name too long")
	}
	if f.Action != nil {
		if err := validateURL(*f.Action, true); err != nil {
			return fmt.Errorf("action: %w", err)
		}
	}
	switch f.Method {
	case "get", "post", "dialog":
	default:
		return errors.New("method must be get, post or dialog")
	}
	if f.FieldCount == nil || *f.FieldCount < 0 || *f.FieldCount > maxFieldCount {
		return fmt.Errorf("field_count must be 0 to %d", maxFieldCount)
	}
	return nil
}

// validateURL accepts an absolute http or https URL, and a relative reference
// (no scheme) when allowRelative is set. Any other scheme, such as javascript:, fails.
func validateURL(raw string, allowRelative bool) error {
	if len(raw) > maxURLLength {
		return fmt.Errorf("longer than %d characters", maxURLLength)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("not a URL")
	}
	if allowRelative && u.Scheme == "" {
		return nil
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("not an absolute http or https URL")
	}
	return nil
}
