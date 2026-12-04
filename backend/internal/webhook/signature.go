package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// The Webfuse docs do not state the signature encoding or which bytes it
// covers. Every real delivery to production up to 2026-12-04 matched hex
// HMAC-SHA256 over the gunzipped body (BACKEND.md, Signature check). The
// header prefix was not observed, so the known ones are stripped.
var headerPrefixes = []string{"sha256=", "v1,"}

// Verify reports whether header is the hex HMAC-SHA256 of plain, the gunzipped body.
func Verify(secret []byte, header string, plain []byte) bool {
	got := strings.TrimSpace(header)
	for _, p := range headerPrefixes {
		got = strings.TrimPrefix(got, p)
	}
	if got == "" {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(plain)
	want := hex.EncodeToString(mac.Sum(nil))
	// The docs do not give the hex case.
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(got)), []byte(want)) == 1
}
