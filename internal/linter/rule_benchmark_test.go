package linter

import (
	"fmt"
	"go/ast"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/rules"
)

// ruleVisit is one call the walk makes to a rule: the node and the state around it.
type ruleVisit struct {
	node       ast.Node
	parent     ast.Node
	stack      []ast.Node
	fn         *rules.FunctionContext
	loopDepth  int
	constDepth int
}

// visitRecorder is a rule that records the calls instead of checking anything.
type visitRecorder struct{ visits []ruleVisit }

func (*visitRecorder) Name() string        { return "recorder" }
func (*visitRecorder) Targets() []ast.Node { return nil }

func (v *visitRecorder) Run(runner *rules.Runner, node ast.Node) {
	v.visits = append(v.visits, ruleVisit{
		node:       node,
		parent:     runner.Parent,
		stack:      slices.Clone(runner.Stack),
		fn:         runner.CurrentFunc,
		loopDepth:  runner.LoopDepth,
		constDepth: runner.ConstDepth,
	})
}

// ruleFixture replays the walk over one file for a single rule, so a measurement holds that
// rule and nothing of the walk.
type ruleFixture struct {
	rule   rules.Rule
	runner rules.Runner
	visits []ruleVisit
	issues []rules.Issue
}

func (f *ruleFixture) run() int {
	f.issues = f.issues[:0]
	f.runner.Memo = nil

	for i := range f.visits {
		v := &f.visits[i]
		f.runner.Parent, f.runner.Stack, f.runner.CurrentFunc = v.parent, v.stack, v.fn
		f.runner.LoopDepth, f.runner.ConstDepth = v.loopDepth, v.constDepth

		if v.fn != nil {
			v.fn.Memo = nil
		}

		f.rule.Run(&f.runner, v.node)
	}

	return len(f.issues)
}

// ruleFixtures parses src and returns a fixture for every rule of .github/ci/corpus.json,
// the config that turns all of them on.
func ruleFixtures(tb testing.TB, src string) []*ruleFixture {
	tb.Helper()

	cfg, err := config.Read(filepath.Join("..", "..", ".github", "ci", "corpus.json"))
	if err != nil {
		tb.Fatal(err)
	}

	cfg.Performance.Caching = new(bool)
	l := New(cfg, Options{})

	pkg, parseIssues := l.parseSources([]string{"bench.go"}, [][]byte{[]byte(src)}, nil)
	if len(parseIssues) > 0 {
		tb.Fatalf("the source does not parse: %+v", parseIssues)
	}

	recorder := &visitRecorder{}
	recording := &ActiveRules{}
	seen := map[rules.Rule]bool{}
	var active []rules.Rule

	slots, all := reflect.ValueOf(recording).Elem(), reflect.ValueOf(l.ActiveRules).Elem()
	for i := range slots.NumField() {
		if slots.Type().Field(i).Type != reflect.TypeFor[[]rules.Rule]() {
			continue
		}

		slots.Field(i).Set(reflect.ValueOf([]rules.Rule{recorder}))

		for _, rule := range all.Field(i).Interface().([]rules.Rule) {
			if !seen[rule] {
				seen[rule] = true
				active = append(active, rule)
			}
		}
	}

	runner := rules.Runner{File: pkg.pkgFiles[0], Src: pkg.pkgSrcs[0], Fset: pkg.fset, Cfg: cfg}
	l.runFile(&runner, runner.File, recording)

	runner.ConstCandidates = l.buildConstCandidates(AnalysisParams{parsedPackage: pkg, rules: l.ActiveRules})

	fixtures := make([]*ruleFixture, 0, len(active))

	for _, rule := range active {
		f := &ruleFixture{rule: rule, runner: runner}
		f.runner.Issues = &f.issues
		f.runner.IssuesCount = new(uint16)

		for _, v := range recorder.visits {
			for _, target := range rule.Targets() {
				if reflect.TypeOf(target) == reflect.TypeOf(v.node) {
					f.visits = append(f.visits, v)
				}
			}
		}

		if len(f.visits) == 0 {
			tb.Fatalf("%s: the source has no node for it", rule.Name())
		}

		// The first run grows the issue slice; the next ones reuse it.
		f.run()

		fixtures = append(fixtures, f)
	}

	return fixtures
}

// cleanSource is code no rule reports. It has what the rules look at, such as several
// results, slices built in loops and wrapped errors, so they do their work and find nothing.
func cleanSource() string {
	var src strings.Builder

	src.WriteString(`// Package clean has nothing to report.
package clean

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	yaml "example.com/go-yaml"
)

const limit = 12

var ErrEmpty = errors.New("empty input")

`)

	const copies = 40
	for i := range copies {
		fmt.Fprintf(&src, `// Store%[1]d keeps items.
type Store%[1]d struct {
	Name  string
	Items []string
	open  bool
}

// Load reads the items of a file, up to a limit.
func (s *Store%[1]d) Load(ctx context.Context, path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %%s: %%w", path, err)
	}

	var kept []string
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || len(kept) == limit {
			continue
		}

		kept = append(kept, line)
	}

	return kept, ctx.Err()
}

// Save%[1]d writes a store.
func Save%[1]d(s *Store%[1]d, path string) error {
	if len(s.Items) == 0 {
		return ErrEmpty
	}

	out, err := yaml.Marshal(s.Items)
	if err != nil {
		return fmt.Errorf("encode %%s: %%w", s.Name, err)
	}

	defer fmt.Println("saved", path)

	total := 0
	for i := 0; i < len(out); i++ {
		total += int(out[i])
	}

	return os.WriteFile(path, out, 0o600)
}

func split%[1]d(s, sep string) (*Store%[1]d, map[string]int, bool) {
	head, tail, found := strings.Cut(s, sep)
	return &Store%[1]d{Name: head}, map[string]int{tail: limit}, found
}

`, i)
	}

	return src.String()
}

// A rule that finds nothing must not allocate: that is what it does on nearly every node.
func TestRulesDoNotAllocateOnCleanCode(t *testing.T) {
	for _, f := range ruleFixtures(t, cleanSource()) {
		if n := f.run(); n != 0 {
			t.Errorf("%s reports %d issues on the clean source, such as %+v", f.rule.Name(), n, f.issues[0])
			continue
		}

		if allocs := testing.AllocsPerRun(10, func() { f.run() }); allocs != 0 {
			t.Errorf("%s: %v allocations per run, want none", f.rule.Name(), allocs)
		}
	}
}

// BenchmarkRule measures each rule alone, on code it reports and on code it does not. The
// second is what most code is: a rule must not allocate there.
func BenchmarkRule(b *testing.B) {
	spec := benchmarkCorpusSpec{funcsPerFile: 40, lineLength: 96}

	for _, source := range []struct{ name, src string }{
		{"clean", cleanSource()},
		{"issues", benchmarkFileSource(spec, 0, 0)},
	} {
		for _, f := range ruleFixtures(b, source.src) {
			b.Run(f.rule.Name()+"/"+source.name, func(b *testing.B) {
				b.ReportAllocs()

				issues := 0
				for b.Loop() {
					issues = f.run()
				}

				b.ReportMetric(float64(issues), "issues/op")
			})
		}
	}
}
