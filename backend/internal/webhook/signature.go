package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// The Webfuse docs do not state the encoding of the signature, nor whether it
// covers the gzipped or the plain body (BACKEND.md, Signature check). Every
// variant below is a full HMAC with the secret, so accepting all of them
// weakens nothing. Drop the variants that never match once a real delivery is
// saved in testdata.
var headerPrefixes = []string{"sha256=", "v1,"}

// Verify reports which variant of the signature header matched, if any.
func Verify(secret []byte, header string, raw, plain []byte) (variant string, ok bool) {
	got := strings.TrimSpace(header)
	for _, p := range headerPrefixes {
		got = strings.TrimPrefix(got, p)
	}
	if got == "" {
		return "", false
	}

	bodies := []struct {
		name string
		body []byte
	}{{"plain", plain}, {"raw", raw}}
	for _, b := range bodies {
		mac := hmac.New(sha256.New, secret)
		mac.Write(b.body)
		sum := mac.Sum(nil)
		candidates := []struct {
			name  string
			value string
		}{
			{"hex", hex.EncodeToString(sum)},
			{"base64", base64.StdEncoding.EncodeToString(sum)},
		}
		for _, c := range candidates {
			// Hex is compared case-insensitively; Python and Go print lower case, but the docs do not say.
			want, have := c.value, got
			if c.name == "hex" {
				have = strings.ToLower(have)
			}
			if subtle.ConstantTimeCompare([]byte(have), []byte(want)) == 1 {
				return c.name + "(" + b.name + ")", true
			}
		}
	}
	return "", false
}

// Variants lists the names Verify can return, for the mismatch log.
func Variants() []string {
	return []string{"hex(plain)", "base64(plain)", "hex(raw)", "base64(raw)"}
}
