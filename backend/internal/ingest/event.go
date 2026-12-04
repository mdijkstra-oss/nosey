package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"reflect"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// Kind is the type of a key event (ARCHITECTURE.md, Events).
type Kind string

const (
	KindNavigation    Kind = "navigation"
	KindFormSubmitted Kind = "form_submitted"
)

// Base holds the fields every kind has.
type Base struct {
	ID  string             `json:"id" format:"uuid"`
	At  wiretime.Timestamp `json:"at"`
	URL string             `json:"url" maxLength:"2048"`
}

// Detail holds the fields of one kind. Each kind has its own type.
type Detail interface{ kind() Kind }

type Navigation struct{}

type FormSubmitted struct {
	Form Form `json:"form"`
}

func (Navigation) kind() Kind    { return KindNavigation }
func (FormSubmitted) kind() Kind { return KindFormSubmitted }

// Form describes a submitted form. It never holds field values.
// Pointers keep "absent" apart from "empty", so a body round-trips unchanged.
type Form struct {
	ID         *string `json:"id,omitempty" maxLength:"256"`
	Name       *string `json:"name,omitempty" maxLength:"256"`
	Action     *string `json:"action,omitempty" maxLength:"2048"`
	Method     string  `json:"method" enum:"get,post,dialog"`
	FieldCount int     `json:"field_count" minimum:"0" maximum:"500"`
}

// The wire shape of each kind: its kind value, the base fields and its detail.
type (
	NavigationEvent struct {
		Kind Kind `json:"kind" enum:"navigation"`
		Base
		Navigation
	}
	FormSubmittedEvent struct {
		Kind Kind `json:"kind" enum:"form_submitted"`
		Base
		FormSubmitted
	}
)

// Event is the ingest body (BACKEND.md, Ingest body): one of the kinds above,
// chosen by kind. The tags hold the field rules. Resolve holds the URL rules.
type Event struct {
	Base
	Detail Detail
}

func (Event) Schema(r huma.Registry) *huma.Schema {
	nav := r.Schema(reflect.TypeFor[NavigationEvent](), true, "")
	form := r.Schema(reflect.TypeFor[FormSubmittedEvent](), true, "")
	return &huma.Schema{
		OneOf: []*huma.Schema{nav, form},
		Discriminator: &huma.Discriminator{PropertyName: "kind", Mapping: map[string]string{
			string(KindNavigation): nav.Ref, string(KindFormSubmitted): form.Ref,
		}},
	}
}

func (e *Event) UnmarshalJSON(b []byte) error {
	var head struct{ Kind Kind }
	if err := json.Unmarshal(b, &head); err != nil {
		return err
	}
	switch head.Kind {
	case KindNavigation:
		var v NavigationEvent
		err := json.Unmarshal(b, &v)
		*e = Event{v.Base, v.Navigation}
		return err
	case KindFormSubmitted:
		var v FormSubmittedEvent
		err := json.Unmarshal(b, &v)
		*e = Event{v.Base, v.FormSubmitted}
		return err
	}
	return fmt.Errorf("unknown kind %q", head.Kind)
}

func (e Event) MarshalJSON() ([]byte, error) {
	switch d := e.Detail.(type) {
	case Navigation:
		return json.Marshal(NavigationEvent{KindNavigation, e.Base, d})
	case FormSubmitted:
		return json.Marshal(FormSubmittedEvent{KindFormSubmitted, e.Base, d})
	}
	return nil, fmt.Errorf("event %s has no detail", e.ID)
}

// Resolve runs after the schema check, so Detail is set.
func (e *Event) Resolve(_ huma.Context, prefix *huma.PathBuffer) []error {
	var errs []error
	if err := checkURL(e.URL, false); err != nil {
		errs = append(errs, &huma.ErrorDetail{Location: prefix.With("url"), Message: err.Error(), Value: e.URL})
	}
	if f, ok := e.Detail.(FormSubmitted); ok && f.Form.Action != nil {
		if err := checkURL(*f.Form.Action, true); err != nil {
			errs = append(errs, &huma.ErrorDetail{Location: prefix.With("form.action"), Message: err.Error(), Value: *f.Form.Action})
		}
	}
	return errs
}

// checkURL accepts an absolute http or https URL, and a relative reference
// (no scheme) when relative is set. Any other scheme, such as javascript:, fails.
func checkURL(raw string, relative bool) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("not a URL")
	}
	if relative && u.Scheme == "" {
		return nil
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("not an absolute http or https URL")
	}
	return nil
}
