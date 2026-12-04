package ingest

import (
	"errors"
	"net/url"

	"github.com/danielgtaylor/huma/v2"

	"github.com/mdijkstra-oss/nosey/backend/internal/wiretime"
)

// Kind is the type of a key event (ARCHITECTURE.md, Events).
type Kind string

const (
	KindNavigation    Kind = "navigation"
	KindFormSubmitted Kind = "form_submitted"
)

// Event is the ingest body (BACKEND.md, Ingest body). The tags hold the field
// rules. Resolve holds the rules that span fields or need URL parsing.
type Event struct {
	ID   string             `json:"id" format:"uuid"`
	Kind Kind               `json:"kind" enum:"navigation,form_submitted"`
	At   wiretime.Timestamp `json:"at"`
	URL  string             `json:"url" maxLength:"2048"`
	Form *Form              `json:"form,omitempty"`
}

// Form describes a submitted form. It never holds field values.
// Pointers keep "absent" apart from "empty", so a fixture round-trips unchanged.
type Form struct {
	ID         *string `json:"id,omitempty" maxLength:"256"`
	Name       *string `json:"name,omitempty" maxLength:"256"`
	Action     *string `json:"action,omitempty" maxLength:"2048"`
	Method     string  `json:"method" enum:"get,post,dialog"`
	FieldCount int     `json:"field_count" minimum:"0" maximum:"500"`
}

func (e *Event) Resolve(_ huma.Context, prefix *huma.PathBuffer) []error {
	var errs []error
	if err := checkURL(e.URL, false); err != nil {
		errs = append(errs, &huma.ErrorDetail{Location: prefix.With("url"), Message: err.Error(), Value: e.URL})
	}
	switch {
	case e.Kind == KindNavigation && e.Form != nil:
		errs = append(errs, &huma.ErrorDetail{Location: prefix.With("form"), Message: "navigation does not take form"})
	case e.Kind == KindFormSubmitted && e.Form == nil:
		errs = append(errs, &huma.ErrorDetail{Location: prefix.With("form"), Message: "form_submitted needs form"})
	}
	return errs
}

func (f *Form) Resolve(_ huma.Context, prefix *huma.PathBuffer) []error {
	if f.Action == nil {
		return nil
	}
	if err := checkURL(*f.Action, true); err != nil {
		return []error{&huma.ErrorDetail{Location: prefix.With("action"), Message: err.Error(), Value: *f.Action}}
	}
	return nil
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
