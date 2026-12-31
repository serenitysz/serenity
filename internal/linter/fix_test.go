package linter

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// formatFile must write what format.Node does, whether or not the imports are sorted.
func TestFormatFile_MatchesGofmt(t *testing.T) {
	t.Parallel()

	const body = "\n\n// F has  comments.\nfunc F( ) int { /* a */ return 0XFF + 0B1 + 1E3 } // b\n"

	cases := map[string]struct {
		imports string
		sorted  bool
	}{
		"none":           {"", true},
		"single":         {`import "os"`, true},
		"sorted":         {"import (\n\t\"fmt\" // f\n\t\"os\"\n)", true},
		"sorted groups":  {"import (\n\t\"os\"\n\n\t// other\n\n\t\"a.b/c\"\n)", true},
		"unsorted":       {"import (\n\t\"os\" // o\n\t\"fmt\"\n)", false},
		"unsorted group": {"import (\n\t\"os\"\n\n\t\"b\"\n\t\"a\"\n)", false},
		"duplicates":     {"import (\n\t\"os\"\n\t\"os\"\n)", false},
		"second block":   {"import \"C\"\nimport (\n\t\"os\"\n\t\"fmt\"\n)", false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fset := token.NewFileSet()

			file, err := parser.ParseFile(fset, "x.go", "package x\n\n"+tc.imports+body, parser.ParseComments|parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}

			if got := importsSorted(fset, file); got != tc.sorted {
				t.Errorf("importsSorted = %v, want %v", got, tc.sorted)
			}

			var want, got bytes.Buffer
			if err := format.Node(&want, fset, file); err != nil {
				t.Fatal(err)
			}

			if err := formatFile(&got, fset, file); err != nil {
				t.Fatal(err)
			}

			if got.String() != want.String() {
				t.Errorf("got\n%s\nwant\n%s", &got, &want)
			}
		})
	}
}

// After a run that fixes one file, the issues left in the package are those a new run finds:
// the file that was not fixed keeps the issues of the first pass.
func TestWrite_ReportsWhatIsLeftInThePackage(t *testing.T) {
	t.Parallel()

	src := map[string]string{
		"a.go": "package p\n\nimport (\n\t\"os\"\n)\n\nvar limit = 3\n\nfunc F(n int) int {\n\tn += 1\n\tother = n\n\treturn n + len(os.Args)\n}\n",
		"b.go": "package p\n\nvar other = 1\n\nvar name = \"b\"\n\nfunc G() int { return limit + len(name) }\n",
	}
	cfg := newConfig(warn("use-inc-dec", "use-const"), false)

	written, fixed := lintSources(t, src, cfg, Options{Write: true})
	if fixed["a.go"] == src["a.go"] || fixed["b.go"] != src["b.go"] {
		t.Fatalf("want only a.go fixed, got\n%s\n%s", fixed["a.go"], fixed["b.go"])
	}

	left := slices.DeleteFunc(written, func(issue rules.Issue) bool { return issue.WasFixed() })
	fresh, _ := lintSources(t, fixed, cfg, Options{})

	if got, want := issueLines(left), issueLines(fresh); len(got) != 2 || !slices.Equal(got, want) {
		t.Fatalf("got %q, want the two constants of %q", got, want)
	}
}

func fixConfig() *rules.Config {
	return newConfig(warn("use-inc-dec", "no-unwrapped-errors", "use-error-string-format", "use-slice-capacity",
		"use-context-first", "no-bool-literal-compare", "no-redundant-import-alias"), false)
}

// Only what a fix replaces changes, and a file that was formatted stays formatted.
func TestWrite_KeepsTheRestOfTheFile(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"a file that is not formatted": {
			"package p\n\nfunc  F( n int )int{\n  n += 1 ; m:=n   // odd\n  m   +=   1\n\n\n  return m }",
			"package p\n\nfunc  F( n int )int{\n  n++ ; m:=n   // odd\n  m++\n\n\n  return m }",
		},
		"Windows line breaks": {
			"package p\r\n\r\nfunc F(n int) int {\r\n\tn += 1 // n\r\n\treturn n\r\n}\r\n",
			"package p\r\n\r\nfunc F(n int) int {\r\n\tn++ // n\r\n\treturn n\r\n}\r\n",
		},
		"aligned comments": {
			"package p\n\nfunc F(n, long int) int {\n\tn += 1       // a\n\tlong = n + 1 // b\n\treturn n\n}\n",
			"package p\n\nfunc F(n, long int) int {\n\tn++          // a\n\tlong = n + 1 // b\n\treturn n\n}\n",
		},
		"comments that move": {
			"package p\n\nfunc F(n, m int) int {\n\tn += 1 // a\n\tm = 2  // b\n\treturn n\n}\n",
			"package p\n\nfunc F(n, m int) int {\n\tn++   // a\n\tm = 2 // b\n\treturn n\n}\n",
		},
		"comments out of line": {
			"package p\n\nfunc F(n, m int) int {\n\tn += 1 // a\n\tm = 2 // b\n\treturn n\n}\n",
			"package p\n\nfunc F(n, m int) int {\n\tn++ // a\n\tm = 2 // b\n\treturn n\n}\n",
		},
		"a byte order mark": {
			"\uFEFFpackage p\n\nfunc F(n int) {\n\tn += 1\n}\n",
			"\uFEFFpackage p\n\nfunc F(n int) {\n\tn++\n}\n",
		},
		"a raw string with Windows line breaks": {
			"package p\r\n\r\nimport \"errors\"\r\n\r\nfunc F() error {\r\n\treturn errors.New(`Bad\r\nthing.`)\r\n}\r\n",
			"package p\r\n\r\nimport \"errors\"\r\n\r\nfunc F() error {\r\n\treturn errors.New(`bad\r\nthing`)\r\n}\r\n",
		},
		"a fix in a fix": {
			"package p\n\nfunc F(ok bool) bool {\n\treturn ok == false == false == true != false\n}\n",
			"package p\n\nfunc F(ok bool) bool {\n\treturn ok\n}\n",
		},
		"two fixes that need an import": {
			"package p\n\nimport str \"strings\"\n\nfunc F(g func() error) error {\n\tif err := g(); err != nil {\n\t\treturn err\n\t}\n\n" +
				"\terr := g()\n\tif err != nil {\n\t\treturn err\n\t}\n\n\treturn nil\n}\n\nvar _ = str.ToLower\n",
			"package p\n\nimport (\n\t\"fmt\"\n\tstr \"strings\"\n)\n\nfunc F(g func() error) error {\n\tif err := g(); err != nil {\n\t\treturn fmt.Errorf(\"%w\", err)\n\t}\n\n" +
				"\terr := g()\n\tif err != nil {\n\t\treturn fmt.Errorf(\"%w\", err)\n\t}\n\n\treturn nil\n}\n\nvar _ = str.ToLower\n",
		},
		"a parameter list": {
			"package p\n\nimport \"context\"\n\nfunc F(\n\ta int,\n\tb, c string,\n\tctx context.Context,\n) {\n}\n",
			"package p\n\nimport \"context\"\n\nfunc F(\n\tctx context.Context,\n\ta int,\n\tb, c string,\n) {\n}\n",
		},
		"contexts in a line": {
			"package p\n\nimport \"context\"\n\nfunc F(a int, ctx context.Context, b string, parent context.Context, c ...int) {}\n",
			"package p\n\nimport \"context\"\n\nfunc F(ctx context.Context, parent context.Context, a int, b string, c ...int) {}\n",
		},
		"slices": {
			"package p\n\nfunc F(in []int) ([]int, []int, []int) {\n\ta := make([]int, 0)\n\tb := []int{}\n\tvar c []int\n\n\tfor _, v := range in {\n\t\ta = append(a, v)\n\t\tb = append(b, v)\n\t\tc = append(c, v)\n\t}\n\n\treturn a, b, c\n}\n",
			"package p\n\nfunc F(in []int) ([]int, []int, []int) {\n\ta := make([]int, 0, len(in))\n\tb := make([]int, 0, len(in))\n\tc := make([]int, 0, len(in))\n\n\tfor _, v := range in {\n\t\ta = append(a, v)\n\t\tb = append(b, v)\n\t\tc = append(c, v)\n\t}\n\n\treturn a, b, c\n}\n",
		},
	} {
		path := filepath.Join(t.TempDir(), "a.go")
		if err := os.WriteFile(path, []byte(tt.src), 0o600); err != nil {
			t.Fatal(err)
		}

		_, err := New(fixConfig(), Options{Write: true, Unsafe: true}).ProcessPath(path)
		got, readErr := os.ReadFile(path)

		if err != nil || readErr != nil || string(got) != tt.want {
			t.Errorf("%s: got\n%q, %v, %v\nwant\n%q", name, got, err, readErr, tt.want)
		}
	}
}

// A comment in what a fix would replace has no place after it, so there is no fix.
func TestFixesThatWouldDropACommentAreNotOffered(t *testing.T) {
	t.Parallel()

	const src = `package p

import (
	"context"
	strings /* why */ "strings"
)

func F(n int, /* c */ ctx context.Context) {
	n /* a */ += 1
	n += /* a */ 1
	n += 1 /* kept */
}

func G(in []int, ok bool) []int {
	var out /* a */ []int
	b := []int{ /* none */ }
	_ = ok /* a */ == true
	_ = false == /* a */ ok

	for _, v := range in {
		out = append(out, v)
		b = append(b, v)
	}

	return append(out, len(strings.ToLower("")))
}
`

	issues, _ := lintSources(t, map[string]string{"a.go": src}, fixConfig(), Options{})
	fixable := 0

	for _, issue := range issues {
		if issue.IsFixable() {
			fixable++

			if issue.Line != 11 {
				t.Errorf("line %d has a fix", issue.Line)
			}
		}

		if issue.IsFixable() != (issue.Fix != nil) {
			t.Errorf("line %d: fixable is %v without its edits", issue.Line, issue.IsFixable())
		}
	}

	if len(issues) != 9 || fixable != 1 {
		t.Errorf("got %d issues and %d with a fix, want 9 and 1", len(issues), fixable)
	}
}

// A check followed by --write applies the fixes that the cache has, with the same result.
func TestWrite_UsesTheFixesOfTheCache(t *testing.T) {
	const src = "package p\n\nimport \"os\"\n\nfunc F(g func() error, n int, ok bool) error {\n\tif err := g(); err != nil {\n\t\treturn err\n\t}\n\n" +
		"\tif err := os.Remove(\"a\"); err != nil {\n\t\treturn err\n\t}\n\n\tn += 1\n\t_ = ok == true == false\n\t//serenity:ignore use-inc-dec: test\n\tn += 1\n\n\treturn nil\n}\n"

	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	run := func(cached, check bool) (issues []rules.Issue, suppressed, passes int, fixed string) {
		cfg := fixConfig()
		cfg.Cache.Off = rules.Off(!cached)
		dir := t.TempDir()
		path := filepath.Join(dir, "a.go")

		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}

		if check {
			if _, err := New(cfg, Options{}).ProcessPath(dir); err != nil {
				t.Fatal(err)
			}
		}

		l := New(cfg, Options{Write: true, Unsafe: true})

		issues, err := l.ProcessPath(dir)
		if err != nil {
			t.Fatal(err)
		}

		for i := range issues {
			issues[i].Path, issues[i].Fix = "", nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		// What the run stored is what is left.
		if again, err := New(cfg, Options{Write: true, Unsafe: true}).ProcessPath(dir); err != nil || len(again) != 0 {
			t.Errorf("a second run found %v, %v", again, err)
		}

		return issues, l.Suppressed(), l.FixPasses(), string(data)
	}

	wantIssues, wantSuppressed, wantPasses, want := run(false, false)
	if wantSuppressed != 1 || wantPasses != 2 || len(wantIssues) != 5 {
		t.Fatalf("got %d issues, %d suppressed and %d passes, want 5, 1 and 2", len(wantIssues), wantSuppressed, wantPasses)
	}

	for _, check := range []bool{false, true} {
		issues, suppressed, passes, got := run(true, check)
		if got != want || !slices.Equal(issues, wantIssues) || suppressed != wantSuppressed || passes != wantPasses {
			t.Errorf("after a check %v: got %v, %d, %d and\n%s\nwant\n%s", check, issues, suppressed, passes, got, want)
		}
	}
}

// Once a fix changes a file, the run lints those again that depend on others. What it asks a file that the cache
// has is what it would ask one that it linted.
func TestWrite_AsksTheFilesOfTheCache(t *testing.T) {
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	for _, f := range sampled(fixtures(t)) {
		// With a file for each declaration, most do not depend on others.
		src := splitDeclarations(f.src)
		if src == nil {
			continue
		}

		clause, _, _ := clauseOf(f.src[slices.Min(slices.Collect(maps.Keys(f.src)))])
		src["fixable.go"] = clause + "\n\nfunc fixable(n int) int {\n\tn += 1\n\n\treturn n\n}\n"

		f.cfg.Linter.Rules = maps.Clone(f.cfg.Linter.Rules)
		maps.Copy(f.cfg.Linter.Rules, warn("use-inc-dec"))

		run := func(dir string, cached, write bool) string {
			f.cfg.Cache.Off = rules.Off(!cached)
			issues, err := New(f.cfg, Options{Write: write}).ProcessPath(dir)

			return fmt.Sprintf("%q, %v, %q", issueLines(issues), err, readSources(t, dir))
		}

		dir, without := writeSources(t, src), writeSources(t, src)
		run(dir, true, false)

		if got, want := run(dir, true, true), run(without, false, true); got != want {
			t.Errorf("%s: after a check it writes\n%s\nand without the cache\n%s", f.name, got, want)
		}

		if got, want := run(dir, true, false), run(without, false, false); got != want {
			t.Errorf("%s: then a check says\n%s\nand without the cache\n%s", f.name, got, want)
		}
	}
}

// The fix setting says which runs apply the fixes of a rule, whatever the rule says of each one.
func TestFixSetting(t *testing.T) {
	t.Parallel()

	configs := singleRuleConfigs(t)
	safe, unsafe := Options{Write: true}, Options{Write: true, Unsafe: true}

	for _, dir := range subdirs(t, goldenRules) {
		name := filepath.Base(dir)
		src, cfg := readSources(t, dir), configs[name]

		plain, _ := lintSources(t, src, cfg, Options{})
		_, fixed := lintSources(t, src, cfg, unsafe)

		if fixes := slices.ContainsFunc(plain, rules.Issue.IsFixable); fixes != (rules.RuleNamed(name).Fixes != 0) {
			t.Errorf("%s has issues with a fix: %v, and the registry says otherwise", name, fixes)
		}

		for _, tt := range []struct {
			setting      string
			flag         uint8
			safe, unsafe map[string]string // the files after a run
		}{
			{"none", 0, src, src},
			{"safe", rules.IssueFixableFlag, fixed, fixed},
			{"unsafe", rules.IssueUnsafeFixableFlag, src, fixed},
		} {
			set := *cfg.Linter.Rules[name]
			set.Fix = tt.setting
			cfg.Linter.Rules[name] = &set

			issues, _ := lintSources(t, src, cfg, Options{})
			compareLines(t, issueLines(issues), issueLines(plain))

			for i, issue := range issues {
				want := tt.flag
				if !plain[i].IsFixable() {
					want = 0
				}

				if issue.Flags != want || (issue.Fix != nil) != (want != 0) {
					t.Errorf("%s with %q: flags %d, want %d: %s", name, tt.setting, issue.Flags, want, issueLines(issues[i:i+1]))
				}
			}

			if _, got := lintSources(t, src, cfg, safe); !maps.Equal(got, tt.safe) {
				t.Errorf("%s with %q: --write gives\n%s\nwant\n%s", name, tt.setting, got, tt.safe)
			}

			if _, got := lintSources(t, src, cfg, unsafe); !maps.Equal(got, tt.unsafe) {
				t.Errorf("%s with %q: --write --unsafe gives\n%s\nwant\n%s", name, tt.setting, got, tt.unsafe)
			}
		}
	}

}

func TestWrite_LeavesAFileThatChangedMeanwhile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "a.go")
	read := &file{path: path, src: []byte("read")}

	// write puts a fix in the file, and returns what the package has then.
	write := func() (*file, error) {
		p := &pkg{files: []*file{{path: path, src: []byte("fixed"), fix: &fixedFile{original: read.src}}}}
		err := p.writeFixes([]*file{read})

		return p.files[0], err
	}

	if err := os.WriteFile(path, []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}

	left, err := write()
	if left != read || err == nil || !strings.Contains(err.Error(), "changed while it was being fixed") {
		t.Errorf("got the file with %q and %v", left.src, err)
	}

	if got, _ := os.ReadFile(path); string(got) != "edited" {
		t.Errorf("the file now has %q", got)
	}

	// A run can find a file by two names, one of them a link. It is fine when the other one has the fix already.
	if err := os.WriteFile(path, []byte("fixed"), 0o600); err != nil {
		t.Fatal(err)
	}

	if left, err := write(); left == read || err != nil {
		t.Errorf("got the file with %q and %v", left.src, err)
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	if left, err := write(); left != read || err == nil {
		t.Error("no error for a file that is gone")
	}

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a file that was removed is back: %v", err)
	}
}

func TestChooseFixes(t *testing.T) {
	t.Parallel()

	shared := &rules.Edit{Text: "i", Start: 0, End: 0}
	fix := func(start, end uint32, text string, next *rules.Edit) rules.Issue {
		return rules.Issue{Line: start, Flags: rules.IssueFixableFlag, Fix: &rules.Edit{Text: text, Start: start, End: end, Next: next}}
	}

	for name, tt := range map[string]struct {
		issues  []rules.Issue
		want    string
		applied int
	}{
		"none":                       {nil, "0123456789", 0},
		"apart":                      {[]rules.Issue{fix(1, 2, "a", nil), fix(5, 7, "b", nil)}, "0a234b789", 2},
		"next to each other":         {[]rules.Issue{fix(1, 3, "a", nil), fix(3, 5, "b", nil)}, "0ab56789", 2},
		"one in another":             {[]rules.Issue{fix(1, 8, "a", nil), fix(3, 5, "b", nil)}, "012b56789", 1},
		"overlap":                    {[]rules.Issue{fix(1, 5, "a", nil), fix(4, 7, "b", nil), fix(6, 9, "c", nil)}, "0a5c9", 2},
		"insertions at a place":      {[]rules.Issue{fix(4, 4, "a", nil), fix(4, 4, "a", nil)}, "0123a456789", 1},
		"an insertion at an edge":    {[]rules.Issue{fix(2, 4, "a", nil), fix(4, 4, "b", nil)}, "01a456789", 1},
		"a shared edit":              {[]rules.Issue{fix(2, 3, "a", shared), fix(5, 6, "b", shared)}, "i01a34b6789", 2},
		"a shared edit and a touch":  {[]rules.Issue{fix(2, 4, "a", shared), fix(3, 6, "b", shared)}, "i01a456789", 1},
		"the second edit is touched": {[]rules.Issue{fix(1, 2, "a", nil), fix(3, 4, "b", &rules.Edit{Start: 1, End: 2})}, "0a23456789", 1},
	} {
		edits, applied := (&Linter{}).chooseFixes(tt.issues)

		if got := string(rules.ApplyEdits([]byte("0123456789"), edits)); got != tt.want || len(applied) != tt.applied {
			t.Errorf("%s: got %q and %d fixes, want %q and %d", name, got, len(applied), tt.want, tt.applied)
		}
	}
}

// Two rules that undo each other stop after maxFixPasses, with a warning.
func TestApplyFixes_StopsWhenItDoesNotSettle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.go")
	src := []byte("package p\n")

	if err := os.WriteFile(path, src, 0o600); err != nil {
		t.Fatal(err)
	}

	l := New(fixConfig(), Options{Write: true})
	l.main.active = func() *ActiveRules {
		return &ActiveRules{File: []rules.Rule{{Check: flipFlop, ID: rules.UseIncDecID}}}
	}

	issues, err := l.ProcessPath(path)
	if err != nil || l.FixPasses() != maxFixPasses {
		t.Fatalf("got %d passes, %v", l.FixPasses(), err)
	}

	fixed := 0
	for _, issue := range issues {
		if issue.WasFixed() {
			fixed++
		}
	}

	if data, _ := os.ReadFile(path); fixed != maxFixPasses || string(data) != string(src) {
		t.Errorf("got %d fixes and %q", fixed, data)
	}
}

func flipFlop(runner *rules.Runner, node ast.Node) {
	name := node.(*ast.File).Name
	other := map[string]string{"p": "q", "q": "p"}[name.Name]
	runner.ReportFixable(name.Pos(), rules.Issue{}, runner.Replace(name.Pos(), name.End(), other))
}
