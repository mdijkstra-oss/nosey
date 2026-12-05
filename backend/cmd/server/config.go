package main

import (
	"errors"
	"io/fs"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

// config holds the runtime settings. The names match ARCHITECTURE.md
// (Configuration and secrets). Error messages name a variable, never its value.
type config struct {
	Port             string `env:"PORT" envDefault:"8080"`
	DatabaseURL      string `env:"DATABASE_URL,required,notEmpty"`
	DatabaseOwnerURL string `env:"DATABASE_OWNER_URL,required,notEmpty"`
	// The dashboard reads and the webhook writes share the app pool. The size
	// bounds the connections that this instance takes. The timeout bounds one
	// statement, so a slow dashboard query gives its connection back.
	DatabasePoolSize         int32         `env:"DATABASE_POOL_SIZE" envDefault:"10"`
	DatabaseStatementTimeout time.Duration `env:"DATABASE_STATEMENT_TIMEOUT" envDefault:"5s"`
	WebhookSecret            string        `env:"WEBFUSE_WEBHOOK_SECRET,required,notEmpty"`
	SensitivePaths           []string      `env:"BACKEND_SENSITIVE_PATHS" envDefault:"/checkout,/billing,/settings,/cart,/buy,/signin,/login,/register,/your-account,/order-history,/addresses,/yourpayments,/wallet"`
	APIDocs                  bool          `env:"BACKEND_API_DOCS" envDefault:"false"`
}

// loadConfig reads a local .env file first, if there is one. godotenv keeps
// variables the environment already holds. Production has no .env file.
func loadConfig() (config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return config{}, err
	}
	return env.ParseAs[config]()
}
