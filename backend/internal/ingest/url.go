package ingest

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// Location is what the queries filter on (BACKEND.md, URL handling at ingest).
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
		PathPattern: PathPattern(p),
		Sensitive:   IsSensitive(p, sensitivePrefixes),
	}, nil
}

var (
	digitsOnly = regexp.MustCompile(`^[0-9]+$`)
	hexLike    = regexp.MustCompile(`^[0-9a-fA-F]{8,}$`)
	tokenLike  = regexp.MustCompile(`^[A-Za-z0-9_-]{16,}$`)
	hasLetter  = regexp.MustCompile(`[A-Za-z]`)
	hasDigit   = regexp.MustCompile(`[0-9]`)
	plainKey   = regexp.MustCompile(`^[A-Za-z0-9_.\-\[\]]+$`)
)

// maxPlainKeyLength: a key without "=" that is longer than this is treated as a token.
const maxPlainKeyLength = 32

// PathPattern replaces id-like segments with ":id", so /user/123 and /user/456 group together.
func PathPattern(p string) string {
	segments := strings.Split(p, "/")
	for i, s := range segments {
		if isIDLike(s) {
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

// Redact keeps the query keys and drops their values, the fragment and any
// user info. A part without "=" can itself be a value (?<token>), so it is
// dropped when it looks like one. The audit log is append-only, so a stored
// token could never be removed.
func Redact(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	u.User = nil
	u.Fragment, u.RawFragment = "", ""
	var keys []string
	for pair := range strings.SplitSeq(u.RawQuery, "&") {
		key, _, hasValue := strings.Cut(pair, "=")
		if key == "" || (!hasValue && looksLikeToken(key)) {
			continue
		}
		keys = append(keys, key)
	}
	u.RawQuery = strings.Join(keys, "&")
	u.ForceQuery = false
	return u.String(), nil
}

func looksLikeToken(key string) bool {
	return len(key) > maxPlainKeyLength || !plainKey.MatchString(key)
}
