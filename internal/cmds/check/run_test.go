package check

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/spf13/cobra"
)

func TestValidateOptionsRejectsUnsafeWithoutWrite(t *testing.T) {
	t.Parallel()

	err := validateOptions(&cobra.Command{}, &CheckOptions{Unsafe: true})
	if !errors.Is(err, exception.ErrCommand) {
		t.Fatalf("expected command error, got %v", err)
	}

	if got := exception.Message(err); got != "--unsafe requires --write" {
		t.Fatalf("unexpected validation error: %q", got)
	}
}

// Targets run in the order of the output, so an issue limit keeps the first issues of the
// whole run: "a-b/" and "a.go" sort before and after "a/", not by the bare names.
func TestNormalizeTargetsFollowsOutputOrder(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	for _, dir := range []string{"a", "a-b", "z"} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.WriteFile("a.go", []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveTargets([]string{"z", "a", "a.go", "./a-b/..."})
	if err != nil {
		t.Fatal(err)
	}

	for i := 1; i < len(got); i++ {
		before, after := filepath.Join(got[i-1], "x.go"), filepath.Join(got[i], "x.go")
		if filepath.Base(got[i-1]) == "a.go" {
			before = got[i-1]
		}

		if filepath.Base(got[i]) == "a.go" {
			after = got[i]
		}

		if before >= after {
			t.Fatalf("%s runs before %s, but sorts after it", got[i-1], got[i])
		}
	}

	if len(got) != 4 {
		t.Fatalf("got %d targets, want 4", len(got))
	}
}
