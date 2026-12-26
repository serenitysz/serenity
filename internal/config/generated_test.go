package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/rules"
)

func readGenerated(t *testing.T, value string) (*rules.LinterOptions, error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "serenity.json")
	if err := os.WriteFile(path, []byte(`{"go":{"generated":"`+value+`"}}`), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	return Read(path)
}

func TestReadChecksGoGenerated(t *testing.T) {
	t.Parallel()

	for value, lint := range map[string]bool{"skip": false, "lint": true} {
		cfg, err := readGenerated(t, value)
		if err != nil || cfg.LintsGenerated() != lint {
			t.Errorf("go.generated %q: lints = %v, err = %v", value, cfg.LintsGenerated(), err)
		}
	}

	_, err := readGenerated(t, "ignore")
	if exception.ExitCode(err) != exception.ExitUsage {
		t.Fatalf("expected a config error, got %v", err)
	}

	if !strings.Contains(err.Error(), "go.generated") || exception.Hint(err) == "" {
		t.Fatalf("error should name the setting and carry a hint: %v (hint %q)", err, exception.Hint(err))
	}
}
