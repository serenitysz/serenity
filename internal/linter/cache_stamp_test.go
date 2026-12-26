//go:build linux

package linter

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The cache trusts a file's stamps only when they were stored after the file settled: a
// change in the same clock tick as the last one leaves them equal. It then reads nothing.
func TestCache_StoresStampsOnlyOfSettledFiles(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte("package p\n\nvar A = 41\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stored := func(settledBefore int64) (hit, stamped bool) {
		l := New(magicNumbersConfig(true), Options{})
		l.Cache.settledBefore = settledBefore

		inputs, err := probePackageInputs([]string{path})
		if err != nil {
			t.Fatal(err)
		}

		_, _, hit = l.Cache.loadValidated(inputs)

		if issues, err := l.ProcessPath(path); err != nil || len(issues) != 1 {
			t.Fatalf("got %v, %v, want one issue", issues, err)
		}

		entry, err := l.Cache.entryPath(inputs)
		if err != nil {
			t.Fatal(err)
		}

		data, err := os.ReadFile(entry)
		if err != nil {
			t.Fatal(err)
		}

		dec := cacheDecoder{data: data, off: len(cacheMagic)}
		dec.takeString()
		dec.takeUvarint()

		return hit, dec.takeInput().ChangeTimeUnixNano != 0
	}

	const racy, settled = 0, math.MaxInt64

	if hit, stamped := stored(racy); hit || stamped {
		t.Fatalf("new file: hit %v, stamped %v", hit, stamped)
	}

	if hit, stamped := stored(racy); !hit || stamped {
		t.Fatalf("still racy: hit %v, stamped %v; want its content to be checked", hit, stamped)
	}

	if hit, stamped := stored(settled); !hit || !stamped {
		t.Fatalf("settled: hit %v, stamped %v; want the stamps written back", hit, stamped)
	}

	if os.Getuid() != 0 {
		if err := os.Chmod(path, 0); err != nil { // changes its ctime, so it must be read, and cannot
			t.Fatal(err)
		}

		inputs, _ := probePackageInputs([]string{path})
		if _, _, hit := New(magicNumbersConfig(true), Options{}).Cache.loadValidated(inputs); hit {
			t.Fatal("trusted a file whose stamps changed")
		}

		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// A file put in place of another, with the same size and modification time.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	other := path + ".new"
	if err := os.WriteFile(other, []byte("package p\n\nvar A = 42\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.Chtimes(other, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	if err := os.Rename(other, path); err != nil {
		t.Fatal(err)
	}

	if hit, _ := stored(settled); hit {
		t.Fatal("trusted a file that replaced another")
	}
}
