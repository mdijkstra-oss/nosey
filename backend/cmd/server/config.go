package main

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
}
