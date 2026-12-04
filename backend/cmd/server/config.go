package main

import (
	"errors"
	"io/fs"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"

	"github.com/mdijkstra-oss/nosey/backend/internal/dashboard"
	"github.com/mdijkstra-oss/nosey/backend/internal/ingest"
)

// config holds the runtime settings. The names match ARCHITECTURE.md
// (Configuration and secrets). Error messages name a variable, never its value.
type config struct {
	Port              string   `env:"PORT" envDefault:"8080"`
	DatabaseURL       string   `env:"DATABASE_URL,required,notEmpty"`
	DatabaseOwnerURL  string   `env:"DATABASE_OWNER_URL,required,notEmpty"`
	WebhookSecret     string   `env:"WEBFUSE_WEBHOOK_SECRET,required,notEmpty"`
	BasicAuthUser     string   `env:"BACKEND_BASIC_AUTH_USER,required,notEmpty"`
	BasicAuthPassword string   `env:"BACKEND_BASIC_AUTH_PASSWORD,required,notEmpty"`
	CORSOrigin        string   `env:"BACKEND_CORS_ORIGIN" envDefault:"*"`
	SensitivePaths    []string `env:"BACKEND_SENSITIVE_PATHS" envDefault:"/checkout,/billing,/settings"`
	APIDocs           bool     `env:"BACKEND_API_DOCS" envDefault:"false"`
}

// loadConfig reads a local .env file first, if there is one. godotenv keeps
// variables the environment already holds. Production has no .env file.
func loadConfig() (config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return config{}, err
	}
	return env.ParseAs[config]()
}

func (c config) ingestConfig() ingest.Config {
	return ingest.Config{SensitivePaths: c.SensitivePaths, CORSOrigin: c.CORSOrigin}
}

func (c config) dashboardConfig() dashboard.Config {
	return dashboard.Config{Login: dashboard.Login{User: c.BasicAuthUser, Password: c.BasicAuthPassword}}
}
