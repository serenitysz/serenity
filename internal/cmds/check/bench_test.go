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

func benchCorpus(b *testing.B) []rules.Issue {
	b.Helper()

	benchOnce.Do(func() {
		root := os.Getenv("SERENITY_BENCH_CORPUS")
		if root == "" {
			out, err := exec.Command("go", "env", "GOROOT").Output()
			if err != nil {
				benchErr = err
				return
			}

			root = filepath.Join(strings.TrimSpace(string(out)), "src")
		}

		if _, err := os.Stat(root); err != nil {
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

func BenchmarkConcise(b *testing.B)  { benchmarkFormat(b, formatConcise) }
func BenchmarkJSON(b *testing.B)     { benchmarkFormat(b, formatJSON) }
func BenchmarkSARIF(b *testing.B)    { benchmarkFormat(b, formatSARIF) }
func BenchmarkGitHub(b *testing.B)   { benchmarkFormat(b, formatGitHub) }
func BenchmarkPretty(b *testing.B)   { benchmarkFormat(b, formatPretty) }
func BenchmarkMarkdown(b *testing.B) { benchmarkFormat(b, formatMarkdown) }
