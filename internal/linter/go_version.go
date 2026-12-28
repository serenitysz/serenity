package linter

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/serenitysz/serenity/internal/rules"
)

const (
	// oldestGo is what go takes for a go.mod that does not say it.
	oldestGo = 16
	// ofRoot is a bit that the version of a folder has when the go.mod is in the folder itself.
	ofRoot = 1 << 16
)

// goVersions has the minor version of Go 1 that the code of each folder is for, once a rule asks, with
// ofRoot when the folder is the one of the module.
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
		minor = goMinor(string(src)) | ofRoot
	} else if above := filepath.Dir(dir); above != dir {
		minor = v.find(above) &^ ofRoot
	} else {
		minor = rules.NewestGo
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

// goFor returns what goVersions has for the folder of p, which its issues depend on from then on.
func (l *Linter) goFor(p *pkg) int {
	minor := p.goMinor.Load()
	if minor == 0 {
		minor = int32(l.goVersions.of(filepath.Dir(p.files[0].path)))
		p.goMinor.Store(minor)
	}

	return int(minor)
}
