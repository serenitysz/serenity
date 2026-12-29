package linter

import (
	"path/filepath"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// ProcessPath returns the issues of a run over one target, in output order.
func (l *Linter) ProcessPath(target string) ([]rules.Issue, error) {
	return l.collect(target)
}

func (l *Linter) collect(targets ...string) ([]rules.Issue, error) {
	var all []rules.Issue

	err := l.Run(targets, func() Renderer {
		return func(issues []rules.Issue, _ Sources) func() error {
			kept := append([]rules.Issue(nil), issues...)

			return func() error {
				all = append(all, kept...)
				return nil
			}
		}
	})

	return all, err
}

// packageOf returns a package of l whose files have the given text, whatever is on the disk.
func packageOf(l *Linter, paths []string, srcs [][]byte) *pkg {
	p := newPackage(newPackageJob(filepath.Dir(paths[0]), paths), paths)
	p.job.place = l.main.top

	for i, f := range p.files {
		f.reading.Do(func() { f.src = srcs[i] })
	}

	return p
}

// lintAll lints the files of p one after the other.
func lintAll(tb testing.TB, l *Linter, p *pkg) (issues []rules.Issue) {
	tb.Helper()

	for i := range p.files {
		l.lintFile(p, i)
	}

	if err := l.closePackage(p); err != nil {
		tb.Fatal(err)
	}

	for _, f := range p.files {
		issues = append(issues, f.issues...)
	}

	return issues
}

// loadInputs returns the files at paths as the cache knows them, with their texts.
func loadInputs(paths []string) ([]packageInput, error) {
	inputs, err := probePackageInputs(nil, paths)
	if err != nil {
		return nil, err
	}

	return inputs, loadPackageSources(inputs)
}
