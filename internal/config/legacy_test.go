package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStderr returns what fn writes to stderr.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	old := os.Stderr
	os.Stderr = w

	defer func() { os.Stderr = old }()

	fn()
	w.Close()

	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	return string(out)
}

func TestRead_UnusedParamsKey(t *testing.T) {
	tests := []struct {
		name     string
		file     string
		body     string
		severity string // empty: the rule is off
		warnings int
	}{
		{"new key", "serenity.json", `{"linter":{"rules":{"correctness":{"unusedParams":{"severity":"error"}}}}}`, "error", 0},
		{"old key", "serenity.json", `{"linter":{"rules":{"correctness":{"ununsedParams":{"severity":"warn"}}}}}`, "warn", 1},
		{"both, new first", "serenity.json", `{"linter":{"rules":{"correctness":{"unusedParams":{"severity":"error"},"ununsedParams":{"severity":"warn"}}}}}`, "error", 1},
		{"both, old first", "serenity.json", `{"linter":{"rules":{"correctness":{"ununsedParams":{"severity":"warn"},"unusedParams":{"severity":"error"}}}}}`, "error", 1},
		{"old name only as a value", "serenity.json", `{"linter":{"rules":{"correctness":{"emptyBlock":{"severity":"warn","exclude":["ununsedParams"]}}}}}`, "", 0},
		{"neither", "serenity.json", `{"linter":{"rules":{"correctness":{"use":true}}}}`, "", 0},
		{"comments", "serenity.jsonc", `{"linter":{"rules":{"correctness":{/* "ununsedParams" */"unusedParams":{"severity":"error"},}}}} // ununsedParams`, "error", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.file)
			if err := os.WriteFile(path, []byte(tt.body), 0o644); err != nil {
				t.Fatal(err)
			}

			severity := ""
			stderr := captureStderr(t, func() {
				cfg, err := Read(path)
				if err != nil {
					t.Fatal(err)
				}

				if rule := cfg.Linter.Rules.Correctness.UnusedParams; rule != nil {
					severity = rule.Severity
				}
			})

			if severity != tt.severity {
				t.Errorf("severity = %q, want %q", severity, tt.severity)
			}

			if got := strings.Count(stderr, "use unusedParams instead"); got != tt.warnings {
				t.Errorf("got %d warnings, want %d: %q", got, tt.warnings, stderr)
			}
		})
	}
}
