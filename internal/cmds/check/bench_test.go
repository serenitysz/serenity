package check

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

// Benchmarks render the issues the recommended rules find in the Go standard library
// (GOROOT/src, ~500k issues). Set SERENITY_BENCH_CORPUS to use another tree.
var (
	benchOnce   sync.Once
	benchIssues []rules.Issue
	benchErr    error
)

// benchRoot returns the folder that the benchmarks check.
func benchRoot() (string, error) {
	root := os.Getenv("SERENITY_BENCH_CORPUS")
	if root == "" {
		out, err := exec.Command("go", "env", "GOROOT").Output()
		if err != nil {
			return "", err
		}

		root = filepath.Join(strings.TrimSpace(string(out)), "src")
	}

	_, err := os.Stat(root)

	return root, err
}

func benchCorpus(b *testing.B) []rules.Issue {
	b.Helper()

	benchOnce.Do(func() {
		root, err := benchRoot()
		if err != nil {
			benchErr = err
			return
		}

		benchErr = linter.New(config.Default(), linter.Options{}).Run([]string{root}, func() linter.Renderer {
			return func(issues []rules.Issue, _ linter.Sources) func() error {
				kept := slices.Clone(issues)

				return func() error {
					benchIssues = append(benchIssues, kept...)
					return nil
				}
			}
		})
	})

	if benchErr != nil {
		b.Skipf("no benchmark corpus: %v", benchErr)
	}

	return benchIssues
}

// benchmarkFormat renders on one goroutine, in the chunks a run makes.
func benchmarkFormat(b *testing.B, f outputFormat) {
	issues := benchCorpus(b)

	b.ReportAllocs()

	for b.Loop() {
		docs := newDocuments(newReport(rules.DefaultFailOn), []*output{{w: io.Discard, spec: outputSpec{format: f, path: "report"}}})
		render := docs.newRenderer()

		for part := range slices.Chunk(issues, 1024) {
			if err := render(part, nil)(); err != nil {
				b.Fatal(err)
			}
		}

		if err := docs.close(); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportMetric(float64(len(issues)), "issues")
}

// BenchmarkCheck is a whole run without the cache, with the rules of a new config and then with every one. The
// compiler optimizes Serenity for its CPU profile, default.pgo: CONTRIBUTING.md says how to make it again.
func BenchmarkCheck(b *testing.B) {
	root, err := benchRoot()
	if err != nil {
		b.Skipf("no benchmark corpus: %v", err)
	}

	for _, preset := range []string{rules.Recommended, rules.All} {
		cfg := config.Default()
		cfg.Linter.Rules = config.PresetRules(preset)
		cfg.Cache.Off = true

		b.Run(preset, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				outs := []*output{{w: io.Discard, spec: outputSpec{format: formatJSON, path: "report"}}}
				docs := newDocuments(newReport(rules.DefaultFailOn), outs)

				if err := linter.New(cfg, linter.Options{}).Run([]string{root}, docs.newRenderer); err != nil {
					b.Fatal(err)
				}

				if err := docs.close(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkConcise(b *testing.B)  { benchmarkFormat(b, formatConcise) }
func BenchmarkJSON(b *testing.B)     { benchmarkFormat(b, formatJSON) }
func BenchmarkSARIF(b *testing.B)    { benchmarkFormat(b, formatSARIF) }
func BenchmarkGitHub(b *testing.B)   { benchmarkFormat(b, formatGitHub) }
func BenchmarkPretty(b *testing.B)   { benchmarkFormat(b, formatPretty) }
func BenchmarkMarkdown(b *testing.B) { benchmarkFormat(b, formatMarkdown) }
