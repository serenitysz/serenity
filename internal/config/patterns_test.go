package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
)

// A naming pattern that does not compile used to switch the rule off without a word.
func TestReadRejectsInvalidNamingPattern(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "serenity.json")
	src := `{"linter":{"use":true,"rules":{"naming":{"use":true,"exportedIdentifiers":{"severity":"warn","pattern":"^[A-Z"}}}}}`

	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	_, err := Read(path)
	if exception.ExitCode(err) != exception.ExitUsage {
		t.Fatalf("expected a config error, got %v", err)
	}

	if !strings.Contains(err.Error(), "exportedIdentifiers.pattern") || exception.Hint(err) == "" {
		t.Fatalf("error should name the setting and carry a hint: %v (hint %q)", err, exception.Hint(err))
	}
}
