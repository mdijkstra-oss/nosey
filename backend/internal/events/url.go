package events

import (
	"errors"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// Location is what the queries filter on (BACKEND.md, Event rules).
type Location struct {
	Host        string
	Path        string
	PathPattern string
	Sensitive   bool
}

// Locate splits an absolute URL into the filter columns.
func Locate(raw string, sensitivePrefixes []string) (Location, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return Location{}, err
	}
	p := u.Path
	if p == "" {
		p = "/"
	}
	return Location{
		Host:        strings.ToLower(u.Hostname()),
		Path:        p,
		PathPattern: PathPattern(u.EscapedPath()),
		Sensitive:   IsSensitive(p, sensitivePrefixes),
	}, nil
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

// SensitivePrefixes turns the configured list into lower-case path prefixes
// with a leading slash and no trailing slash. Empty entries are dropped.
func SensitivePrefixes(paths []string) []string {
	var out []string
	for _, p := range paths {
		p = strings.TrimRight(strings.ToLower(strings.TrimSpace(p)), "/")
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		out = append(out, p)
	}
	return out
}

// IsSensitive reports if p is a configured prefix or below one, case-insensitive.
// The path is cleaned first, so "//checkout" or "/a/../checkout" cannot step around the list.
func IsSensitive(p string, prefixes []string) bool {
	clean := strings.ToLower(path.Clean("/" + p))
	for _, prefix := range prefixes {
		if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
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
func Redact(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	p := u.EscapedPath()
	if p == "" && u.Host != "" {
		p = "/"
	}
	return origin(u) + PathPattern(p), nil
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
