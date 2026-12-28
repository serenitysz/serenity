package readfile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")

	for _, size := range []int{0, 1, 511, 512, 513, 1 << 20, 1<<20 + 1, 5} {
		want := bytes.Repeat([]byte{'x', 'y', 'z'}, size)[:size]
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}

		for range 3 { // in new memory, and then in that of the text before
			got, err := File(path)
			if err != nil || got == nil || !bytes.Equal(got, want) {
				t.Fatalf("%d bytes: got %d bytes (nil: %v), %v", size, len(got), got == nil, err)
			}

			clear(got)
			Free(got)
		}
	}

	if _, err := File(path + "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}

	if _, err := File(t.TempDir()); err == nil {
		t.Fatal("read a directory")
	}

	if want, err := os.ReadFile("/proc/self/limits"); err == nil {
		if got, err := File("/proc/self/limits"); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("a file that says it has no size: %d bytes, %v; want %d", len(got), err, len(want))
		}
	}
}

// Two texts in use never share memory, whatever was freed: a slice of another size, twice as much or
// nothing at all.
func TestFreeOnlyTakesWholeMemory(t *testing.T) {
	Free(nil)
	Free(make([]byte, 0, 700))
	Free(make([]byte, 16))

	a, b := buffer(600), buffer(600)
	if cap(a) != 1024 || cap(b) != 1024 {
		t.Fatalf("got memory of %d and %d bytes for 600", cap(a), cap(b))
	}

	if &a[:1][0] == &b[:1][0] {
		t.Fatal("two texts share their memory")
	}
}

func BenchmarkFile(b *testing.B) {
	path := filepath.Join(b.TempDir(), "file")
	if err := os.WriteFile(path, make([]byte, 14<<10), 0o644); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()

	for b.Loop() {
		text, err := File(path)
		if err != nil {
			b.Fatal(err)
		}

		Free(text)
	}
}

func TestStat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	stamp, err := Stat(path)
	if err != nil || stamp.Size != 4 || stamp.ModTime != info.ModTime().UnixNano() {
		t.Fatalf("got %+v, %v, want the size and the time of %v", stamp, err, info)
	}

	// Setting the same time again is a change too. It shows once the clock of the file system ticks.
	for again, start := stamp, time.Now(); HasChangeTime && again.ChangeTime == stamp.ChangeTime; again, _ = Stat(path) {
		if time.Since(start) > 5*time.Second {
			t.Fatalf("still %+v after changes", again)
		}

		if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := Stat(path + "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
}
