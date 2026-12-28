package linter

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const (
	// newestGo stands for code without a go.mod, which go builds with all that it has.
	newestGo = math.MaxInt32
	// oldestGo is what go takes for a go.mod that does not say it.
	oldestGo = 16
)

// goVersions has the minor version of Go 1 that the code of each folder is for, once a rule asks.
type goVersions struct {
	mu     sync.Mutex
	minors map[string]int
}

// of returns the version for a folder: that of its go.mod, or of the closest one above it.
func (v *goVersions) of(dir string) int {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.minors == nil {
		v.minors = map[string]int{}
	}

	return v.find(dir)
}

func (v *goVersions) find(dir string) int {
	minor, known := v.minors[dir]
	if known {
		return minor
	}

	if src, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
		minor = goMinor(string(src))
	} else if above := filepath.Dir(dir); above != dir {
		minor = v.find(above)
	} else {
		minor = newestGo
	}

	v.minors[dir] = minor

	return minor
}

// goMinor returns the version in the text of a go.mod, such as 26 for "go 1.26.0".
func goMinor(mod string) int {
	for line := range strings.Lines(mod) {
		if version, ok := strings.CutPrefix(line, "go 1."); ok {
			rest := strings.TrimLeft(version, "0123456789")
			minor, _ := strconv.Atoi(version[:len(version)-len(rest)])

			return minor
		}
	}

	return oldestGo
}

// goFor returns the function that tells the rules which version of Go the code of p is for.
func (l *Linter) goFor(p *pkg) func() int {
	return func() int {
		minor := p.goMinor.Load()
		if minor == 0 {
			minor = int32(l.goVersions.of(filepath.Dir(p.files[0].path)))
			p.goMinor.Store(minor)
		}

		return int(minor)
	}
}
