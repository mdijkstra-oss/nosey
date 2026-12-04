package webhook_test

import (
	"bytes"
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/webhook"
)

const secret = "test-secret"

func sign(body []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return mac.Sum(nil)
}

func hexSign(body []byte) string { return hex.EncodeToString(sign(body)) }

func gzipped(b []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return buf.Bytes()
}

func TestVerifyAcceptsHexOfPlainBody(t *testing.T) {
	plain := []byte(`{"category":"space.session.started"}`)
	sum := hex.EncodeToString(sign(plain))
	cases := []struct {
		name   string
		header string
	}{
		{"lower-case hex", sum},
		{"upper-case hex", strings.ToUpper(sum)},
		{"sha256= prefix", "sha256=" + sum},
		{"v1, prefix", "v1," + sum},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a header with the hex HMAC of the plain body
			header := tc.header

			// ⚡ When the signature is checked
			ok := webhook.Verify([]byte(secret), header, plain)

			// ✅ Then it matches
			if !ok {
				t.Error("rejected")
			}
		})
	}
}

func TestVerifyRejects(t *testing.T) {
	plain := []byte(`{"category":"space.session.started"}`)
	other := hmac.New(sha256.New, []byte("other-secret"))
	other.Write(plain)
	cases := []struct {
		name   string
		header string
	}{
		{"empty header", ""},
		{"prefix only", "sha256="},
		{"other secret", hex.EncodeToString(other.Sum(nil))},
		{"signature of another body", hex.EncodeToString(sign([]byte("{}")))},
		{"truncated", hex.EncodeToString(sign(plain))[:32]},
		{"base64 of plain body", base64.StdEncoding.EncodeToString(sign(plain))},
		{"hex of gzipped body", hex.EncodeToString(sign(gzipped(plain)))},
		{"base64 of gzipped body", base64.StdEncoding.EncodeToString(sign(gzipped(plain)))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a header that is not the hex HMAC of the plain body
			header := tc.header

			// ⚡ When the signature is checked
			ok := webhook.Verify([]byte(secret), header, plain)

			// ✅ Then it does not match
			if ok {
				t.Error("accepted")
			}
		})
	}
}
