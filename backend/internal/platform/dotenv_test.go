package platform_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mdijkstra-oss/nosey/backend/internal/platform"
)

func TestLoadDotEnvKeepsTheEnvironment(t *testing.T) {
	// 📦 Given a .env file and one of its keys already in the environment
	path := filepath.Join(t.TempDir(), ".env")
	content := "# comment\nNOSEY_DOTENV_SET=from-file\nexport NOSEY_DOTENV_NEW=\"quoted\"\n"
	writeErr := os.WriteFile(path, []byte(content), 0o600)
	t.Setenv("NOSEY_DOTENV_SET", "from-env")
	t.Cleanup(func() { _ = os.Unsetenv("NOSEY_DOTENV_NEW") })

	// ⚡ When the file is loaded
	err := platform.LoadDotEnv(path)

	// ✅ Then only the missing key is set, without quotes
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got := os.Getenv("NOSEY_DOTENV_SET"); got != "from-env" {
		t.Errorf("NOSEY_DOTENV_SET = %q, want from-env", got)
	}
	if got := os.Getenv("NOSEY_DOTENV_NEW"); got != "quoted" {
		t.Errorf("NOSEY_DOTENV_NEW = %q, want quoted", got)
	}
}

func TestLoadDotEnvMissingFile(t *testing.T) {
	// 📦 Given a path with no file
	path := filepath.Join(t.TempDir(), ".env")

	// ⚡ When it is loaded
	err := platform.LoadDotEnv(path)

	// ✅ Then nothing fails
	if err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}
