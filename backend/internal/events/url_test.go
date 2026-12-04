package events_test

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/events"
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

			// ⚡ When its pattern is made
			got := events.PathPattern(in)

			// ✅ Then only id-like segments become :id
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestIsSensitive(t *testing.T) {
	cases := map[string]bool{
		"/checkout":         true,
		"/checkout/step2":   true,
		"/CHECKOUT":         true,
		"/checkout/":        true,
		"//checkout":        true,
		"/a/../checkout":    true,
		"/checkouts":        false,
		"/checkout-help":    false,
		"/cart":             false,
		"/user/settings":    true,
		"/settings/2fa":     true,
		"/en/checkout":      true,
		"/account/billing":  true,
		"/account/Billing/": true,
		"/my/settings.html": false,
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			// 📦 Given a path and the default list

			// ⚡ When it is checked
			got := events.IsSensitive(in, sensitive)

			// ✅ Then it is sensitive only when a listed word is one full segment of it
			if got != want {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

// The extension test (extension/src/shared/url.test.ts) reads the same file,
// so the two rules cannot drift.
const urlCasesFile = "../../../packages/api/url-cases.json"

func TestRedact(t *testing.T) {
	raw, err := os.ReadFile(urlCasesFile)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ In, Out string }
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%s: %d cases, %v", urlCasesFile, len(cases), err)
	}
	for _, c := range cases {
		t.Run(c.In, func(t *testing.T) {
			// 📦 Given an address from the shared cases
			u, err := url.Parse(c.In)
			if err != nil {
				t.Fatal(err)
			}

			// ⚡ When it is redacted
			got := events.Redact(u)

			// ✅ Then only the origin and the path remain, with :id for each id-like segment
			if got != c.Out {
				t.Errorf("got %q, want %q", got, c.Out)
			}
		})
	}
}

func TestRedactKeepsARelativeReferenceRelative(t *testing.T) {
	cases := map[string]string{
		"/pay/42?card=4111#x":              "/pay/:id",
		"pay?card=4111":                    "pay",
		"//Shop.example.com/pay?card=4111": "//shop.example.com/pay",
	}
	for in, want := range cases {
		t.Run(in, func(t *testing.T) {
			// 📦 Given a form action without a scheme
			u, err := url.Parse(in)
			if err != nil {
				t.Fatal(err)
			}

			// ⚡ When it is redacted
			got := events.Redact(u)

			// ✅ Then it stays relative, without its query and fragment
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestLocate(t *testing.T) {
	// 📦 Given an upper-case host with a port, and an id in the path
	u, err := url.Parse("https://Shop.Example.COM:443/User/42?q=1")
	if err != nil {
		t.Fatal(err)
	}
	want := events.Location{Host: "shop.example.com", Path: "/User/:id", PathPattern: "/User/:id", Sensitive: false}

	// ⚡ When it is located
	loc := events.Locate(u, sensitive)

	// ✅ Then the host is lower case without the port, and the path keeps its case and loses its id
	if loc != want {
		t.Errorf("got %+v, want %+v", loc, want)
	}
}

func TestSensitiveSegmentsNormalises(t *testing.T) {
	// 📦 Given a list with spaces, case, trailing slashes and an empty entry
	raw := []string{" /Checkout/ ", "billing", "", " /settings"}

	// ⚡ When it is normalised
	got := events.SensitiveSegments(raw)

	// ✅ Then each entry is lower case with one leading slash
	if strings.Join(got, ",") != "/checkout,/billing,/settings" {
		t.Errorf("got %v", got)
	}
}
