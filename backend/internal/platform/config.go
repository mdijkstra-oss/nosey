package platform

import (
	"errors"
	"fmt"
	"strings"
)

// Config holds the runtime settings. The names match ARCHITECTURE.md (Configuration and secrets).
type Config struct {
	Port              string
	DatabaseURL       string
	DatabaseOwnerURL  string
	WebhookSecret     []byte
	BasicAuthUser     string
	BasicAuthPassword string
	CORSOrigin        string
	SensitivePaths    []string
}

const (
	defaultPort           = "8080"
	defaultCORSOrigin     = "*"
	defaultSensitivePaths = "/checkout,/billing,/settings"
)

// LoadConfig reads the settings through getenv. Errors name the missing
// variables, never a value.
func LoadConfig(getenv func(string) string) (Config, error) {
	var missing []string
	required := func(name string) string {
		v := getenv(name)
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}
	withDefault := func(name, def string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return def
	}

	cfg := Config{
		Port:              withDefault("PORT", defaultPort),
		DatabaseURL:       required("DATABASE_URL"),
		DatabaseOwnerURL:  required("DATABASE_OWNER_URL"),
		WebhookSecret:     []byte(required("WEBFUSE_WEBHOOK_SECRET")),
		BasicAuthUser:     required("BACKEND_BASIC_AUTH_USER"),
		BasicAuthPassword: required("BACKEND_BASIC_AUTH_PASSWORD"),
		CORSOrigin:        withDefault("BACKEND_CORS_ORIGIN", defaultCORSOrigin),
		SensitivePaths:    ParseSensitivePaths(withDefault("BACKEND_SENSITIVE_PATHS", defaultSensitivePaths)),
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	if len(cfg.SensitivePaths) == 0 {
		return Config{}, errors.New("BACKEND_SENSITIVE_PATHS holds no path")
	}
	return cfg, nil
}

// ParseSensitivePaths splits a comma-separated list into lower-case path
// prefixes with a leading slash and no trailing slash.
func ParseSensitivePaths(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		p = strings.TrimRight(p, "/")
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
