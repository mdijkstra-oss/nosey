package ingest_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

var sensitive = []string{"/checkout", "/billing", "/settings"}

func TestPathPattern(t *testing.T) {
	cases := map[string]string{
		"/":                         "/",
		"/user/123/orders/9f2c41aa": "/user/:id/orders/:id",
		"/item/7f8c1c1e-1f0b-4a51-9d8e-2b6a8f2e9c11": "/item/:id",
		"/s/sZQM9askvSCqSa2I2cJfQJujA":               "/s/:id",
		"/blog/my-first-post":                        "/blog/my-first-post",
		"/products/shoes":                            "/products/shoes",
		"/token/abcdefghijklmnopqrstu":               "/token/abcdefghijklmnopqrstu",
		"/v2/api":                                    "/v2/api",
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			// 📦 Given a path
			p := in

			// ⚡ When its pattern is made
			got := ingest.PathPattern(p)

			// ✅ Then only id-like segments become :id
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestIsSensitive(t *testing.T) {
	cases := map[string]bool{
		"/checkout":       true,
		"/checkout/step2": true,
		"/CHECKOUT":       true,
		"/checkout/":      true,
		"//checkout":      true,
		"/a/../checkout":  true,
		"/checkouts":      false,
		"/cart":           false,
		"/user/settings":  false,
		"/settings/2fa":   true,
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			// 📦 Given a path and the default prefixes
			p := in

			// ⚡ When it is checked
			got := ingest.IsSensitive(p, sensitive)

			// ✅ Then a prefix matches itself and paths below it only
			if got != want {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestRedact(t *testing.T) {
	cases := map[string]string{
		"https://a.example/reset?token=abc&email=x%40y.z#top":             "https://a.example/reset?token&email",
		"https://shop.example.com/checkout?step=2":                        "https://shop.example.com/checkout?step",
		"https://user:pw@a.example/p":                                     "https://a.example/p",
		"https://a.example/p?":                                            "https://a.example/p",
		"https://a.example/p#only-fragment":                               "https://a.example/p",
		"https://a.example:8443/p?flag":                                   "https://a.example:8443/p?flag",
		"https://a.example/p?items[]=1&a.b_c-d":                           "https://a.example/p?items[]&a.b_c-d",
		"https://a.example/p?eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0&page=2": "https://a.example/p?page",
		"https://a.example/p?abc%2Fdef&flag":                              "https://a.example/p?flag",
		"https://a.example/p?" + strings.Repeat("a", 33):                  "https://a.example/p",
		"https://a.example/p?" + strings.Repeat("a", 32):                  "https://a.example/p?" + strings.Repeat("a", 32),
		"https://a.example/p?" + strings.Repeat("a", 33) + "=1":           "https://a.example/p?" + strings.Repeat("a", 33),
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			// 📦 Given a URL with values that must not reach the append-only log
			raw := in

			// ⚡ When it is redacted
			got, err := ingest.Redact(raw)

			// ✅ Then only the query keys remain, with no fragment or user info
			if err != nil || got != want {
				t.Errorf("got %q (%v), want %q", got, err, want)
			}
		})
	}
}

func TestLocate(t *testing.T) {
	// 📦 Given an upper-case host with a port
	raw := "https://Shop.Example.COM:443/User/42?q=1"
	want := ingest.Location{Host: "shop.example.com", Path: "/User/42", PathPattern: "/User/:id", Sensitive: false}

	// ⚡ When it is located
	loc, err := ingest.Locate(raw, sensitive)

	// ✅ Then the host is lower case without the port, and the path keeps its case
	if err != nil {
		t.Fatal(err)
	}
	if loc != want {
		t.Errorf("got %+v, want %+v", loc, want)
	}
}

func TestSensitivePrefixesNormalises(t *testing.T) {
	// 📦 Given a list with spaces, case, trailing slashes and an empty entry
	raw := []string{" /Checkout/ ", "billing", "", " /settings"}

	// ⚡ When it is normalised
	got := ingest.SensitivePrefixes(raw)

	// ✅ Then each entry is a lower-case prefix with one leading slash
	if strings.Join(got, ",") != "/checkout,/billing,/settings" {
		t.Errorf("got %v", got)
	}
}

func TestClientIP(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		xff    []string
		want   string
	}{
		{"remote address", "203.0.113.7:5555", nil, "203.0.113.7"},
		{"gateway appends the caller last", "10.0.0.1:1", []string{"198.51.100.1, 203.0.113.9"}, "203.0.113.9"},
		{"last header wins", "10.0.0.1:1", []string{"198.51.100.1", "203.0.113.10"}, "203.0.113.10"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 📦 Given a request with a forged first X-Forwarded-For entry
			req := httptest.NewRequest(http.MethodPost, "/v1/events", nil)
			req.RemoteAddr = tc.remote
			for _, v := range tc.xff {
				req.Header.Add("X-Forwarded-For", v)
			}

			// ⚡ When the client address is read
			got := ingest.ClientIP(req)

			// ✅ Then it is the entry the gateway wrote
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
