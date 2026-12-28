package linter

import (
	"fmt"
	"go/ast"
	"go/token"
	"iter"
	"os"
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
	fn         rules.FunctionContext
	loopDepth  int
	constDepth int
}

// recordingRules returns rules that record the calls instead of checking anything, by the list of
// ActiveRules that each is in.
func recordingRules() (visits map[string]*[]ruleVisit, active *ActiveRules) {
	visits, active = map[string]*[]ruleVisit{}, &ActiveRules{}

	for list, add := range ruleLists(active) {
		recorded := &[]ruleVisit{}
		visits[list] = recorded

		add(rules.Rule{Check: func(runner *rules.Runner, node ast.Node) {
			*recorded = append(*recorded, ruleVisit{
				node:       node,
				parent:     runner.Parent,
				stack:      slices.Clone(runner.Stack),
				fn:         runner.CurrentFunc,
				loopDepth:  runner.LoopDepth,
				constDepth: runner.ConstDepth,
			})
		}})
	}

	return visits, active
}

// ruleLists yields the name of each list of active, and what adds a rule to it.
func ruleLists(active *ActiveRules) iter.Seq2[string, func(rules.Rule)] {
	return func(yield func(string, func(rules.Rule)) bool) {
		for field, value := range reflect.ValueOf(active).Elem().Fields() {
			if !field.IsExported() {
				continue
			}

			list := value.Addr().Interface().(*[]rules.Rule)
			if !yield(field.Name, func(rule rules.Rule) { *list = append(*list, rule) }) {
				return
			}
		}
	}
}

// ruleFixture replays the walk over one file for a single rule, so a measurement holds that
// rule and nothing of the walk.
type ruleFixture struct {
	name   string
	rule   []rules.Rule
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

		f.runner.Run(f.rule, v.node)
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

	cfg.Cache.Off = true
	l := New(cfg, Options{})

	fset := token.NewFileSet()

	file, err := l.parseFile(fset, "bench.go", []byte(src), l.ActiveRules.comments)
	if err != nil {
		tb.Fatalf("the source does not parse: %v", err)
	}

	visits, recording := recordingRules()
	runner := rules.Runner{File: file, Src: []byte(src), Fset: fset}
	l.runFile(&runner, runner.File, recording)

	runner.ConstCandidates, _ = fileCandidates(&runner)

	var fixtures []*ruleFixture

	for field, value := range reflect.ValueOf(l.ActiveRules).Elem().Fields() {
		if !field.IsExported() {
			continue
		}

		for _, rule := range value.Interface().([]rules.Rule) {
			f := &ruleFixture{
				name: rules.GetRuleName(rule.ID), rule: []rules.Rule{rule}, runner: runner, visits: *visits[field.Name],
			}
			f.runner.Issues = &f.issues

			// The first run grows the issue slice; the next ones reuse it.
			f.run()

			fixtures = append(fixtures, f)
		}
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

// ErrEmpty is about a file without items.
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

func wait%[1]d(ctx context.Context, found <-chan string) error {
	stop := context.AfterFunc(ctx, func() { println("stopped") })
	defer stop()

	go func() { println("waiting") }()

	select {
	case item := <-found:
		if item == "" {
			return ErrEmpty
		} else if len(item) > limit {
			return errors.New("too long: " + item)
		}
	case <-ctx.Done():
		return ctx.Err()
	}

	return nil
}

func kind%[1]d(err error) string {
	if late, ok := err.(interface{ Timeout() bool }); ok && late.Timeout() {
		return "timeout"
	}

	switch {
	case err == nil:
		return "none"
	case errors.Is(err, ErrEmpty):
		return "empty"
	default:
		return "other"
	}
}

func upload%[1]d(name string) error { panic("not written yet") }

`, i)
	}

	return src.String()
}

// A rule that finds nothing must not allocate: that is what it does on nearly every node.
func TestRulesDoNotAllocateOnCleanCode(t *testing.T) {
	for _, f := range ruleFixtures(t, cleanSource()) {
		if len(f.visits) == 0 {
			t.Errorf("%s: the clean source has no node for it", f.name)
		}

		if n := f.run(); n != 0 {
			t.Errorf("%s reports %d issues on the clean source, such as %+v", f.name, n, f.issues[0])
			continue
		}

		if allocs := testing.AllocsPerRun(10, func() { f.run() }); allocs != 0 {
			t.Errorf("%s: %v allocations per run, want none", f.name, allocs)
		}
	}
}

// BenchmarkRule measures each rule alone, on code it reports, that of its tests, and on code it does not.
// The second is what most code is: a rule must not allocate there.
func BenchmarkRule(b *testing.B) {
	for _, f := range ruleFixtures(b, cleanSource()) {
		f.measure(b, "clean")
	}

	for _, name := range rules.LintRules() {
		src, err := os.ReadFile(filepath.Join(goldenRules, name, "flagged.go"))
		if err != nil {
			b.Fatal(err)
		}

		for _, f := range ruleFixtures(b, string(src)) {
			if f.name == name && len(f.visits) > 0 {
				f.measure(b, "issues")
			}
		}
	}
}

func (f *ruleFixture) measure(b *testing.B, source string) {
	b.Run(f.name+"/"+source, func(b *testing.B) {
		b.ReportAllocs()

		issues := 0
		for b.Loop() {
			issues = f.run()
		}

		b.ReportMetric(float64(issues), "issues/op")
	})
}
