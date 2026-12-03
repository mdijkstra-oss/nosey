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

func TestVerifyAcceptsEveryDocumentedVariant(t *testing.T) {
	plain := []byte(`{"category":"space.session.started"}`)
	raw := gzipped(plain)
	cases := []struct {
		name    string
		header  string
		variant string
	}{
		{"hex of plain", hex.EncodeToString(sign(plain)), "hex(plain)"},
		{"upper-case hex of plain", strings.ToUpper(hex.EncodeToString(sign(plain))), "hex(plain)"},
		{"base64 of plain", base64.StdEncoding.EncodeToString(sign(plain)), "base64(plain)"},
		{"hex of gzipped", hex.EncodeToString(sign(raw)), "hex(raw)"},
		{"base64 of gzipped", base64.StdEncoding.EncodeToString(sign(raw)), "base64(raw)"},
		{"sha256= prefix", "sha256=" + hex.EncodeToString(sign(plain)), "hex(plain)"},
		{"v1, prefix", "v1," + base64.StdEncoding.EncodeToString(sign(plain)), "base64(plain)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a gzipped body and a header in one variant
			header := tc.header

			// ⚡ When the signature is checked
			variant, ok := webhook.Verify([]byte(secret), header, raw, plain)

			// ✅ Then it matches and names the variant
			if !ok || variant != tc.variant {
				t.Errorf("ok %v, variant %q, want %q", ok, variant, tc.variant)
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a header that is not a valid signature of the body
			header := tc.header

			// ⚡ When the signature is checked
			_, ok := webhook.Verify([]byte(secret), header, plain, plain)

			// ✅ Then it does not match
			if ok {
				t.Error("accepted")
			}
		})
	}
}
