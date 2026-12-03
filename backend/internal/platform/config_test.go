package platform_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func TestLoadConfigAppliesDefaults(t *testing.T) {
	// 📦 Given only the required variables
	getenv := env(map[string]string{
		"DATABASE_URL":                "postgres://app",
		"DATABASE_OWNER_URL":          "postgres://owner",
		"WEBFUSE_WEBHOOK_SECRET":      "test-secret",
		"BACKEND_BASIC_AUTH_USER":     "nosey",
		"BACKEND_BASIC_AUTH_PASSWORD": "test-password",
	})

	// ⚡ When the config loads
	cfg, err := platform.LoadConfig(getenv)

	// ✅ Then the documented defaults fill the rest
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Port != "8080" || cfg.CORSOrigin != "*" {
		t.Errorf("port %q, cors %q", cfg.Port, cfg.CORSOrigin)
	}
	if !reflect.DeepEqual(cfg.SensitivePaths, []string{"/checkout", "/billing", "/settings"}) {
		t.Errorf("sensitive paths = %v", cfg.SensitivePaths)
	}
}

func TestLoadConfigNamesMissingVariablesOnly(t *testing.T) {
	// 📦 Given a secret is set but the other required variables are not
	getenv := env(map[string]string{"WEBFUSE_WEBHOOK_SECRET": "test-secret-value"})

	// ⚡ When the config loads
	_, err := platform.LoadConfig(getenv)
	msg := ""
	if err != nil {
		msg = err.Error()
	}

	// ✅ Then the error names each missing variable and never prints a value
	if err == nil {
		t.Fatal("want an error")
	}
	for _, name := range []string{"DATABASE_URL", "DATABASE_OWNER_URL", "BACKEND_BASIC_AUTH_USER", "BACKEND_BASIC_AUTH_PASSWORD"} {
		if !strings.Contains(msg, name) {
			t.Errorf("error %q does not name %s", msg, name)
		}
	}
	if strings.Contains(msg, "test-secret-value") || strings.Contains(msg, "WEBFUSE_WEBHOOK_SECRET") {
		t.Errorf("error %q mentions the set secret", msg)
	}
}

func TestParseSensitivePathsNormalises(t *testing.T) {
	// 📦 Given a list with spaces, case, trailing slashes and an empty entry
	raw := " /Checkout/ ,billing,, /settings"

	// ⚡ When it is parsed
	got := platform.ParseSensitivePaths(raw)

	// ✅ Then each entry is a lower-case prefix with one leading slash
	if !reflect.DeepEqual(got, []string{"/checkout", "/billing", "/settings"}) {
		t.Errorf("got %v", got)
	}
}
