package writefile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The new text can be shorter or longer. The file stays the same one, with its mode and its other names.
func TestReplace(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}

	file, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	before := "before"

	for _, after := range []string{"a", "", "longer than before", "longer than before"} {
		if err := Replace(path, []byte(before), []byte(after)); err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(path)
		if err != nil || string(got) != after {
			t.Errorf("got %q and %v, want %q", got, err, after)
		}

		before = after
	}

	if now, err := os.Stat(path); err != nil || !os.SameFile(file, now) || now.Mode() != file.Mode() {
		t.Errorf("another file is there: %v, %v", now, err)
	}
}

// Replace is for files that exist: one that something removed does not come back.
func TestReplace_LeavesOutWhatIsGone(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "a.go")

	if err := Replace(path, nil, []byte("after")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v", err)
	}

	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("got %v", err)
	}
}
