package events

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// Location is what the queries filter on (BACKEND.md, Event rules). Path and
// PathPattern are the same redacted path: a path with an id is never stored.
type Location struct {
	Host        string
	Path        string
	PathPattern string
	Sensitive   bool
}

// Locate gives the filter columns of a URL.
func Locate(u *url.URL, sensitiveSegments []string) Location {
	pattern := PathPattern(escapedPath(u))
	return Location{
		Host:        strings.ToLower(u.Hostname()),
		Path:        pattern,
		PathPattern: pattern,
		Sensitive:   IsSensitive(u.Path, sensitiveSegments),
	}
}

func escapedPath(u *url.URL) string {
	if p := u.EscapedPath(); p != "" || u.Host == "" {
		return p
	}
	return "/"
}

var (
	digitsOnly = regexp.MustCompile(`^[0-9]+$`)
	hexLike    = regexp.MustCompile(`^[0-9a-fA-F]{8,}$`)
	tokenLike  = regexp.MustCompile(`^[A-Za-z0-9_-]{16,}$`)
	hasLetter  = regexp.MustCompile(`[A-Za-z]`)
	hasDigit   = regexp.MustCompile(`[0-9]`)
)

// PathPattern replaces id-like segments of an escaped path with ":id", so
// /user/123 and /user/456 group together and no id or token is stored. A
// segment is unescaped for the check only, so %2F does not split it.
func PathPattern(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		plain, err := url.PathUnescape(s)
		if err != nil {
			plain = s
		}
		if isIDLike(plain) {
			segments[i] = ":id"
		}
	}
	return strings.Join(segments, "/")
}

func isIDLike(s string) bool {
	switch {
	case s == "":
		return false
	case digitsOnly.MatchString(s), uuid.Validate(s) == nil, hexLike.MatchString(s):
		return true
	default:
		return tokenLike.MatchString(s) && hasLetter.MatchString(s) && hasDigit.MatchString(s)
	}
}

// SensitiveSegments turns the configured list into lower-case entries with a
// leading slash and no trailing slash. Empty entries are dropped.
func SensitiveSegments(paths []string) []string {
	var out []string
	for _, p := range paths {
		p = strings.Trim(strings.ToLower(strings.TrimSpace(p)), "/")
		if p == "" {
			continue
		}
		out = append(out, "/"+p)
	}
	return out
}

// IsSensitive reports if a listed entry is one full segment of p, at any
// place, case-insensitive. So /checkout matches /en/checkout and
// /checkout/step2, not /checkouts. The path is cleaned first, so "//checkout"
// or "/a/../checkout" cannot step around the list.
func IsSensitive(p string, segments []string) bool {
	clean := strings.ToLower(path.Clean("/"+p)) + "/"
	for _, segment := range segments {
		if strings.Contains(clean, segment+"/") {
			return true
		}
	}
	return false
}

// Redact cuts a URL to its origin and path and replaces id-like path segments
// with ":id". The query, the fragment and any user info go: each can hold a
// secret, and the audit log is append-only, so a stored one could never be
// removed. The extension makes the same cut before it sends
// (extension/src/shared/url.ts). This is the second layer, for an entry that
// did not come from the extension. Both must pass packages/api/url-cases.json.
func Redact(u *url.URL) string {
	return origin(u) + PathPattern(escapedPath(u))
}

// origin is the scheme and host as a browser writes them: lower case, without
// the default port. A relative reference has none.
func origin(u *url.URL) string {
	host := strings.ToLower(u.Host)
	switch {
	case host == "":
		return ""
	case u.Scheme == "":
		return "//" + host
	case u.Scheme == "http":
		host = strings.TrimSuffix(host, ":80")
	case u.Scheme == "https":
		host = strings.TrimSuffix(host, ":443")
	}
	return u.Scheme + "://" + host
}

// parseURL accepts an absolute http or https URL, and a relative reference
// (no scheme) when relative is set. Any other scheme, such as javascript:, fails.
func parseURL(raw string, relative bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("not a URL")
	}
	if relative && u.Scheme == "" {
		return u, nil
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("not an absolute http or https URL")
	}
	return u, nil
}
