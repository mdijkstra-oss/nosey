package platform

import (
	"errors"
	"io/fs"

	"github.com/joho/godotenv"
)

// LoadDotEnv sets the variables in path that the environment does not already hold.
// A missing file is not an error: production has none.
func LoadDotEnv(path string) error {
	if err := godotenv.Load(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
