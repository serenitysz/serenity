package readfile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestInto(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	buf := make([]byte, 0, 100)

	for _, size := range []int{0, 1, 99, 100, 101, 1 << 20, 5} {
		want := bytes.Repeat([]byte{'x', 'y', 'z'}, size)[:size]
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}

		for _, into := range [][]byte{nil, buf} {
			got, err := Into(into, path)
			if err != nil || got == nil || !bytes.Equal(got, want) {
				t.Fatalf("%d bytes: got %d bytes (nil: %v), %v", size, len(got), got == nil, err)
			}
		}
	}

	if _, err := Into(nil, path+"missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}

	if _, err := Into(nil, t.TempDir()); err == nil {
		t.Fatal("read a directory")
	}

	if want, err := os.ReadFile("/proc/self/limits"); err == nil {
		if got, err := Into(nil, "/proc/self/limits"); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("a file that says it has no size: %d bytes, %v; want %d", len(got), err, len(want))
		}
	}
}
