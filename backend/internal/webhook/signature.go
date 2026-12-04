package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"
)

// Verify reports whether header is the hex HMAC-SHA256 of plain, the gunzipped
// body. The Webfuse docs do not state the signature encoding or which bytes it
// covers. Every real delivery to production up to 2026-12-04 matched this
// (BACKEND.md, Signature check).
func Verify(secret []byte, header string, plain []byte) bool {
	got := strings.TrimSpace(header)
	mac := hmac.New(sha256.New, secret)
	mac.Write(plain)
	want := hex.EncodeToString(mac.Sum(nil))
	// The docs do not give the hex case.
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(got)), []byte(want)) == 1
}
