package linter

import (
	"fmt"
	"go/ast"
	"go/token"
	"iter"
	"maps"
	"math"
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
	order      int          // its place among those of all the lists
	rule       []rules.Rule // the one to run, in a fixture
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
	order := 0

	for list, add := range ruleLists(active) {
		recorded := &[]ruleVisit{}
		visits[list] = recorded

		add(rules.Rule{Check: func(runner *rules.Runner, node ast.Node) {
			order++
			*recorded = append(*recorded, ruleVisit{
				order:      order,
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
	name string
	// missing is a list of nodes that the rule is in and that the file has none of, or "".
	missing string
	runner  rules.Runner
	visits  []ruleVisit
	issues  []rules.Issue
}

func (f *ruleFixture) run() int {
	f.issues = f.issues[:0]
	f.runner.Memo = nil

	for i := range f.visits {
		v := &f.visits[i]
		f.runner.Parent, f.runner.Stack, f.runner.CurrentFunc = v.parent, v.stack, v.fn
		f.runner.LoopDepth, f.runner.ConstDepth = v.loopDepth, v.constDepth

		f.runner.Run(v.rule, v.node)
	}

	return len(f.issues)
}

// ruleFixtures parses the text of a file and returns a fixture for every rule of .github/ci/corpus.json, the
// config that turns all of them on.
func ruleFixtures(tb testing.TB, path, src string) []*ruleFixture {
	tb.Helper()

	cfg, err := config.Read(filepath.Join("..", "..", ".github", "ci", "corpus.json"))
	if err != nil {
		tb.Fatal(err)
	}

	lines := cfg.Linter.Rules["max-file-lines"]
	lines.Max = new(uint16(math.MaxUint16)) // the clean source may grow
	cfg.Linter.Rules["max-file-lines"] = lines

	cfg.Cache.Off = true
	l := New(cfg, Options{})

	fset := token.NewFileSet()

	file, err := l.parseFile(fset, path, []byte(src), l.ActiveRules.comments)
	if err != nil {
		tb.Fatalf("the source does not parse: %v", err)
	}

	visits, recording := recordingRules()
	runner := rules.Runner{File: file, Src: []byte(src), Fset: fset, Issues: new([]rules.Issue)}
	l.runFile(&runner, runner.File, recording)

	runner.ConstCandidates, _ = fileCandidates(&runner)

	byRule := map[uint16]*ruleFixture{}

	for field, value := range reflect.ValueOf(l.ActiveRules).Elem().Fields() {
		if !field.IsExported() {
			continue
		}

		for _, rule := range value.Interface().([]rules.Rule) {
			f := byRule[rule.ID]
			if f == nil {
				f = &ruleFixture{name: rules.GetRuleName(rule.ID), runner: runner}
				f.runner.Issues, byRule[rule.ID] = &f.issues, f
			}

			if len(*visits[field.Name]) == 0 {
				f.missing = field.Name
			}

			for _, visit := range *visits[field.Name] {
				visit.rule = []rules.Rule{rule}
				f.visits = append(f.visits, visit)
			}
		}
	}

	fixtures := slices.SortedFunc(maps.Values(byRule), func(a, b *ruleFixture) int { return strings.Compare(a.name, b.name) })

	for _, f := range fixtures {
		slices.SortStableFunc(f.visits, func(a, b ruleVisit) int { return a.order - b.order })

		// The first run grows the lists of the runner; the next ones reuse them.
		f.run()
	}

	return fixtures
}

// cleanSource is code no rule reports, with the same types and functions that many times. It has what the rules
// look at, such as several results, slices built in loops and wrapped errors, so they do their work and find nothing.
func cleanSource(copies int) string {
	var src strings.Builder

	src.WriteString(`// Copyright 2026 Acme

// Package clean has nothing to report.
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
		return nil, fmt.Errorf("read %%s for %%s: %%w", path, s.Name, err)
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
	stop := context.AfterFunc(ctx, func() { fmt.Println("stopped") })
	defer stop()

	go func() { fmt.Println("waiting") }()

	select {
	case item := <-found:
		if item == "" {
			return ErrEmpty
		} else if len(item) > limit {
			return errors.New("too long: " + item)
		}
	case <-ctx.Done():
	}

	return ctx.Err()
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
	}

	return "other"
}

func depth%[1]d(err error) int {
	total := 0

	for {
		if err = errors.Unwrap(err); err == nil {
			break
		}

		total++
	}

	return total
}

// text%[1]d writes a value for a log.
func text%[1]d(value any) string {
	text := "none"

	switch v := value.(type) {
	case nil:
	case string:
		text = v
	default:
		text = fmt.Sprint(v)
	}

	return text
}

func upload%[1]d(name string) error { panic("not written yet") }

// size%[1]d is a number, or 0 for a text.
func size%[1]d(v any, trim bool) (total int) {
	switch x := v.(type) {
	case int:
		total = x
	case string:
		if trim && strings.Contains(x, " ") {
			break
		}
	default:
		total = -1
	}

	return total
}

// most%[1]d is a number up to the limit.
func most%[1]d(total int, trim bool) int {
	if total > limit || kind%[1]d(nil) == "" && trim {
		total = limit
	} else {
		total++
	}

	return total
}

`, i)
	}

	return src.String()
}

// A rule that finds nothing must not allocate: that is what it does on nearly every node.
func TestRulesDoNotAllocateOnCleanCode(t *testing.T) {
	for _, f := range ruleFixtures(t, "clean.go", cleanSource(1)) { // more would be over the limits for a file
		if f.missing != "" {
			t.Errorf("%s: the clean source has no %s for it", f.name, f.missing)
		}

		if n := f.run(); n != 0 {
			t.Errorf("%s reports %d issues on the clean source, such as %+v", f.name, n, f.issues[0])
			continue
		}

		// With the race detector, the pools of regexp lose some of what they get: one try without any is enough.
		allocs := 1.0
		for try := 0; try < 10 && allocs != 0; try++ {
			allocs = testing.AllocsPerRun(10, func() { f.run() })
		}

		if allocs != 0 {
			t.Errorf("%s: %v allocations per run, want none", f.name, allocs)
		}
	}
}

// BenchmarkRule measures each rule alone, on code it reports, that of its tests, and on code it does not.
// The second is what most code is: a rule must not allocate there.
func BenchmarkRule(b *testing.B) {
	for _, f := range ruleFixtures(b, "clean.go", cleanSource(40)) {
		f.measure(b, "clean")
	}

	for _, name := range rules.LintRules() {
		path := filepath.Join(goldenRules, name, "flagged.go")

		src, ok := readText(b, path)
		if !ok { // the rule is about tests
			path = strings.TrimSuffix(path, ".go") + "_test.go"
			src, _ = readText(b, path)
		}

		for _, f := range ruleFixtures(b, path, src) {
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
