package check

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

		cfg := config.GenDefaultConfig(new(bool))
		config.ApplyRecommended(cfg)
		benchIssues, benchErr = linter.New(cfg, linter.Options{}).ProcessPath(root)
	})

	if benchErr != nil {
		b.Skipf("no benchmark corpus: %v", benchErr)
	}

	return benchIssues
}

func benchmarkFormat(b *testing.B, write func(io.Writer, *report) error) {
	issues := benchCorpus(b)
	work := make([]rules.Issue, len(issues))

	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		copy(work, issues)
		rep := newReport(work, rules.DefaultFailOn, 0, runtime.GOMAXPROCS(0))

		if err := write(io.Discard, rep); err != nil {
			b.Fatal(err)
		}
	}

	b.ReportMetric(float64(len(issues)), "issues")
}

func BenchmarkReport(b *testing.B) {
	benchmarkFormat(b, func(io.Writer, *report) error { return nil })
}

func BenchmarkConcise(b *testing.B) { benchmarkFormat(b, writeConcise) }
func BenchmarkJSON(b *testing.B)    { benchmarkFormat(b, writeJSON) }
func BenchmarkSARIF(b *testing.B)   { benchmarkFormat(b, writeSARIF) }
func BenchmarkGitHub(b *testing.B)  { benchmarkFormat(b, writeGitHub) }

func BenchmarkPretty(b *testing.B) {
	benchmarkFormat(b, func(w io.Writer, rep *report) error {
		r := newIssueRenderer(w, rep.cwd, nil, true)
		return r.writeAll(rep)
	})
}

func BenchmarkSort(b *testing.B) {
	issues := benchCorpus(b)
	work := make([]rules.Issue, len(issues))
	shuffled := slices.Clone(issues)
	slices.Reverse(shuffled)

	b.ResetTimer()

	for b.Loop() {
		copy(work, shuffled)
		sortIssues(work, runtime.GOMAXPROCS(0))
	}
}
