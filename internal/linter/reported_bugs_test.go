package linter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
)

// Regression tests for problems found while documenting the rules. Each one runs the whole
// pipeline on a real file, in report mode and with --write.

type lintRun struct {
	issues []rules.Issue
	src    string // the file after the run
}

func lintFile(t *testing.T, src string, group rules.LinterRulesGroup, opts Options) lintRun {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

	path := filepath.Join(dir, "sample.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{Use: true, Rules: group, Issues: &rules.LinterIssuesOptions{}},
	}

	issues, err := New(cfg, opts).ProcessPath(path)
	if err != nil {
		t.Fatalf("ProcessPath: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}

	if _, err := parser.ParseFile(token.NewFileSet(), path, data, 0); err != nil {
		t.Fatalf("the run left a file that does not parse: %v\n%s", err, data)
	}

	return lintRun{issues: issues, src: string(data)}
}

func messages(issues []rules.Issue, id uint16) []string {
	var out []string

	for _, issue := range issues {
		if issue.ID == id {
			out = append(out, rules.FormatMessage(issue))
		}
	}

	return out
}

func errorRules(notWrapped, stringFormat bool) rules.LinterRulesGroup {
	group := &rules.ErrorHandlingRulesGroup{Use: true}
	if notWrapped {
		group.ErrorNotWrapped = &rules.LinterBaseRule{Severity: "warn"}
	}
	if stringFormat {
		group.ErrorStringFormat = &rules.LinterBaseRule{Severity: "warn"}
	}

	return rules.LinterRulesGroup{Errors: group}
}

// error-not-wrapped used to flag any `return x`, rewrite `return true` into code that does not
// compile, and turn a nil error into a non-nil one.
func TestErrorNotWrapped_OnlyErrorResultsAndNilSafeFixes(t *testing.T) {
	src := `package sample

import (
	"errors"
	"os"
)

var ErrGone = errors.New("gone")

func ok() bool { return true }

func count(n int) int { return n }

func sentinel() error { return ErrGone }

func unguarded(p string) error {
	_, err := os.Open(p)
	return err
}

func guarded(p string) error {
	_, err := os.Open(p)
	if err != nil {
		return err
	}
	return nil
}

func reassigned(p string) error {
	_, err := os.Open(p)
	if err != nil {
		err = os.Remove(p)
		return err
	}
	return nil
}
`

	report := lintFile(t, src, errorRules(true, false), Options{})

	var flagged []string
	for _, issue := range report.issues {
		if issue.ID != rules.ErrorNotWrappedID {
			continue
		}

		fn := strings.SplitN(rules.FormatMessage(issue), `in function "`, 2)[1]
		fn = fn[:strings.IndexByte(fn, '"')]

		state := "manual"
		if issue.RequiresUnsafeFix() {
			state = "unsafe"
		}

		flagged = append(flagged, fn+":"+state)
	}

	want := "unguarded:manual guarded:unsafe reassigned:manual"
	if got := strings.Join(flagged, " "); got != want {
		t.Fatalf("flagged %q, want %q", got, want)
	}

	// Without --unsafe the file stays as written.
	if run := lintFile(t, src, errorRules(true, false), Options{Write: true}); run.src != src {
		t.Fatalf("--write without --unsafe changed the file:\n%s", run.src)
	}

	fixed := lintFile(t, src, errorRules(true, false), Options{Write: true, Unsafe: true}).src

	if strings.Count(fixed, `fmt.Errorf("%w", err)`) != 1 || !strings.Contains(fixed, "\t\"fmt\"\n") {
		t.Fatalf("expected only the guarded return to be wrapped:\n%s", fixed)
	}

	for _, keep := range []string{"return true", "return n", "return ErrGone", "\treturn err\n}\n\nfunc guarded", "err = os.Remove(p)\n\t\treturn err"} {
		if !strings.Contains(fixed, keep) {
			t.Fatalf("the fix changed %q:\n%s", keep, fixed)
		}
	}
}

func TestErrorNotWrapped_FixReferencesFmtSafely(t *testing.T) {
	guarded := "\nfunc F(err error) error {\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}\n"

	cases := []struct {
		name   string
		header string
		want   string // "" means the fix must not apply
	}{
		{"no imports", "package sample\n", "import \"fmt\"\n"},
		{"single import", "package sample\n\nimport \"os\"\n\nvar _ = os.Args\n", "import (\n\t\"fmt\"\n\t\"os\"\n)"},
		{"alias", "package sample\n\nimport f \"fmt\"\n\nvar _ = f.Sprint\n", `f.Errorf("%w", err)`},
		{"dot import", "package sample\n\nimport . \"fmt\"\n\nvar _ = Sprint\n", `return Errorf("%w", err)`},
		{"another package named fmt", "package sample\n\nimport fmt \"example.com/notfmt\"\n\nvar _ = fmt.X\n", ""},
		{"package-level fmt", "package sample\n\nvar fmt = 1\n", ""},
		{"local fmt", "package sample\n\nfunc F(err error) error {\n\tfmt := 1\n\t_ = fmt\n\tif err != nil {\n\t\treturn err\n\t}\n\treturn nil\n}\n", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			src := tc.header
			if !strings.Contains(src, "func F") {
				src += guarded
			}

			report := lintFile(t, src, errorRules(true, false), Options{})
			wrapped := lintFile(t, src, errorRules(true, false), Options{Write: true, Unsafe: true})

			for _, issue := range report.issues {
				if issue.ID == rules.ErrorNotWrappedID && issue.RequiresUnsafeFix() != (tc.want != "") {
					t.Fatalf("issue %q marked unsafe fix = %v", rules.FormatMessage(issue), issue.RequiresUnsafeFix())
				}
			}

			if tc.want == "" {
				if strings.Contains(wrapped.src, "Errorf") {
					t.Fatalf("expected no fix:\n%s", wrapped.src)
				}

				return
			}

			if !strings.Contains(wrapped.src, tc.want) {
				t.Fatalf("expected %q in:\n%s", tc.want, wrapped.src)
			}
		})
	}
}

// A suppression on the line above used to hide the issue and still be reported as unused,
// and --write fixed suppressed issues anyway.
func TestSuppressionsCoverTheNextLineAndStopFixes(t *testing.T) {
	src := `package sample

func F(x int) int {
	// @serenity-ignore prefer-inc-dec
	x += 1
	x -= 1 // @serenity-ignore prefer-inc-dec
	_ = x
	x += 1
	return x
}
`
	group := rules.LinterRulesGroup{Style: &rules.StyleRulesGroup{Use: true, PreferIncDec: &rules.LinterBaseRule{Severity: "warn"}}}

	for _, write := range []bool{false, true} {
		run := lintFile(t, src, group, Options{Write: write})

		if unused := messages(run.issues, rules.UnusedSuppressionID); len(unused) != 0 {
			t.Fatalf("write=%v: suppressions reported as unused: %q", write, unused)
		}

		if got := messages(run.issues, rules.PreferIncDecID); len(got) != 1 {
			t.Fatalf("write=%v: expected only the unsuppressed line, got %q", write, got)
		}

		if write {
			want := strings.Replace(src, "x += 1\n\treturn", "x++\n\treturn", 1)
			if run.src != want {
				t.Fatalf("--write touched suppressed lines:\n%s", run.src)
			}
		}
	}
}

// error-string-format used to lowercase acronyms and escape backslashes twice.
func TestErrorStringFormat_KeepsAcronymsAndEscapes(t *testing.T) {
	src := "package sample\n\nimport \"errors\"\n\n" +
		"func A() error { return errors.New(\"HTTP request failed.\") }\n" +
		"func B() error { return errors.New(\"Line one\\nline two.\") }\n" +
		"func C() error { return errors.New(`Raw string.`) }\n" +
		"func D() error { return errors.New(\"Read() failed\") }\n" +
		"func E() error { return errors.New(\"Ação falhou!\") }\n" +
		"func F() error { return errors.New(\".\") }\n" +
		"func G() error { return errors.New(\"Bad thing\") }\n"

	report := lintFile(t, src, errorRules(false, true), Options{})

	want := []string{
		`error message "HTTP request failed." in function "A" should not end with punctuation`,
		`error message "Line one\nline two." in function "B" should start with a lowercase letter and should not end with punctuation`,
		`error message "Raw string." in function "C" should start with a lowercase letter and should not end with punctuation`,
		`error message "Ação falhou!" in function "E" should start with a lowercase letter and should not end with punctuation`,
		`error message "." in function "F" should not end with punctuation`,
		`error message "Bad thing" in function "G" should start with a lowercase letter`,
	}

	if got := messages(report.issues, rules.ErrorStringFormatID); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("messages:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	fixed := lintFile(t, src, errorRules(false, true), Options{Write: true}).src

	for _, line := range []string{
		`errors.New("HTTP request failed")`,
		`errors.New("line one\nline two")`,
		"errors.New(`raw string`)",
		`errors.New("Read() failed")`,
		`errors.New("ação falhou")`,
		`errors.New(".")`,
		`errors.New("bad thing")`,
	} {
		if !strings.Contains(fixed, line) {
			t.Fatalf("expected %s in:\n%s", line, fixed)
		}
	}
}

// exported-identifiers used to ask for a doc comment, flag everything without a pattern and
// check parameters and local declarations.
func TestExportedIdentifiers_ChecksOnlyExportedNamesAgainstPattern(t *testing.T) {
	src := `package sample

type Bad_Type struct {
	Bad_Field int
	Good      int
}

type Shape interface{ Bad_Method() }

func Good_Func(Bad_Param int) {
	type Local_Type struct{ Local_Field int }
	var Local_Var = Local_Type{}
	_ = Local_Var
}
`

	rule := func(pattern *string) rules.LinterRulesGroup {
		return rules.LinterRulesGroup{Naming: &rules.NamingRulesGroup{
			Use:                 true,
			ExportedIdentifiers: &rules.AnyPatternBasedRule{Severity: "warn", Pattern: pattern},
		}}
	}

	if got := messages(lintFile(t, src, rule(nil), Options{}).issues, rules.ExportedIdentifiersID); len(got) != 0 {
		t.Fatalf("without a pattern nothing should be flagged, got %q", got)
	}

	got := messages(lintFile(t, src, rule(utils.Ptr("^[A-Z][A-Za-z0-9]*$")), Options{}).issues, rules.ExportedIdentifiersID)
	want := []string{
		`exported type "Bad_Type" does not match the configured naming pattern`,
		`exported field "Bad_Field" does not match the configured naming pattern`,
		`exported method "Bad_Method" does not match the configured naming pattern`,
		`exported function "Good_Func" does not match the configured naming pattern`,
	}

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// prefer-inc-dec used to flag x := 1 and x = 1 as fixable; no-magic-numbers flagged the
// constant that names the number.
func TestPreferIncDecAndMagicNumbersFalsePositives(t *testing.T) {
	src := `package sample

const maxAttempts = 5

const (
	small = 2 * maxAttempts
	big   = iota + 10
)

func F() int {
	x := 1
	x = 1
	x += 1
	return x * 7
}
`

	group := rules.LinterRulesGroup{
		Style:         &rules.StyleRulesGroup{Use: true, PreferIncDec: &rules.LinterBaseRule{Severity: "warn"}},
		BestPractices: &rules.BestPracticesRulesGroup{Use: true, NoMagicNumbers: &rules.LinterBaseRule{Severity: "warn"}},
	}

	run := lintFile(t, src, group, Options{})

	if got := messages(run.issues, rules.PreferIncDecID); len(got) != 1 {
		t.Fatalf("expected only x += 1, got %q", got)
	}

	if got := messages(run.issues, rules.NoMagicNumbersID); len(got) != 1 || !strings.Contains(got[0], `"7"`) {
		t.Fatalf("expected only 7, got %q", got)
	}
}

// bool-literal-expressions rewrote m["b"] != true into !m["b"], which does not compile when
// m holds interface values. Operands not provably bool now need --unsafe.
func TestBoolLiteralExpressions_RewritesOnlyProvablyBoolOperandsSafely(t *testing.T) {
	src := `package sample

type set bool

func F(m map[string]set, a, b int) bool {
	if m["b"] != true {
		return false
	}

	return (a < b) == false
}
`
	group := rules.LinterRulesGroup{Correctness: &rules.CorrectnessRulesGroup{
		Use:                    true,
		BoolLiteralExpressions: &rules.LinterBaseRule{Severity: "warn"},
	}}

	report := lintFile(t, src, group, Options{})

	var states []string
	for _, issue := range report.issues {
		if issue.ID == rules.BoolLiteralExpressionsID {
			states = append(states, fixStateName(issue))
		}
	}

	if got := strings.Join(states, " "); got != "unsafe safe" {
		t.Fatalf("fix states %q, want %q", got, "unsafe safe")
	}

	fixed := lintFile(t, src, group, Options{Write: true}).src
	if !strings.Contains(fixed, `m["b"] != true`) || !strings.Contains(fixed, "return !(a < b)") {
		t.Fatalf("expected only the comparison to be rewritten:\n%s", fixed)
	}
}

func fixStateName(issue rules.Issue) string {
	switch {
	case issue.RequiresUnsafeFix():
		return "unsafe"
	case issue.IsFixable():
		return "safe"
	default:
		return "none"
	}
}

// always-prefer-const resolved names across files with ast.NewPackage, which walks a map: when
// files for different platforms declare the same variable, the object that won changed from
// run to run, and so did the issues.
func TestAlwaysPreferConst_IsDeterministicWithPlatformDuplicates(t *testing.T) {
	dir := t.TempDir()

	files := map[string]string{
		"lookup_plan9.go":   "//go:build plan9\n\npackage sample\n\nvar buffer = 0\n\nvar plan9Only = 3\n",
		"lookup_windows.go": "//go:build windows\n\npackage sample\n\nvar buffer = 0\n",
		"use.go":            "package sample\n\nfunc grow() { buffer = 64 }\n\nfunc local() int {\n\tbuffer := 5\n\treturn buffer\n}\n",
	}

	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	group := rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use:               true,
		AlwaysPreferConst: &rules.LinterBaseRule{Severity: "warn"},
	}}
	cfg := &rules.LinterOptions{Linter: rules.LinterRules{Use: true, Rules: group, Issues: &rules.LinterIssuesOptions{}}}

	var first string

	for run := range 30 {
		issues, err := New(cfg, Options{}).ProcessPath(dir)
		if err != nil {
			t.Fatalf("ProcessPath: %v", err)
		}

		var got []string
		for _, issue := range issues {
			if issue.ID == rules.AlwaysPreferConstID {
				got = append(got, filepath.Base(issue.Path)+":"+rules.FormatMessage(issue))
			}
		}

		sorted := strings.Join(sortedCopy(got), "\n")

		if run == 0 {
			first = sorted
			continue
		}

		if sorted != first {
			t.Fatalf("run %d differs:\n%s\nfirst run:\n%s", run, sorted, first)
		}
	}

	// buffer is assigned in use.go, so neither platform declaration may be reported; the
	// local buffer in local() is never assigned after its declaration either way.
	if strings.Contains(first, `"buffer" `) && strings.Contains(first, "lookup_") {
		t.Fatalf("a mutated package variable was reported:\n%s", first)
	}

	if !strings.Contains(first, `lookup_plan9.go:replace variable "plan9Only"`) {
		t.Fatalf("plan9Only is never assigned and should be reported:\n%s", first)
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}

	return out
}

// Which operands of == true / == false the safe fix may rewrite, decided from syntax alone.
func TestBoolLiteralExpressions_ResolvesBoolIdentsLexically(t *testing.T) {
	src := `package sample

var enabled bool

var loose = 1

func F(flag bool, v any, m map[string]int, xs []bool, s struct{ on bool }) {
	_ = flag == true // safe: bool parameter
	{
		flag := v
		_ = flag == true // not flagged: an any, which does not simplify
	}
	_, ok := m["k"]
	_ = ok == false // safe: comma-ok
	var set bool
	_ = set != true // safe: var of type bool
	less := 1 < 2
	_ = less == true // safe: comparison
	_ = enabled == false // safe: package-level bool
	_ = loose == true // unsafe: package-level int (does not compile anyway)
	_ = other == true // unsafe: declared in another file
	_ = s.on == true // unsafe: selector
	for _, x := range xs {
		_ = x == true // unsafe: range variable
	}
	if cond := v != nil; cond == true { // safe: if init
	}
	func(flag any) {
		_ = flag == true // not flagged: closure parameter shadows
	}(nil)
}
`
	group := rules.LinterRulesGroup{Correctness: &rules.CorrectnessRulesGroup{
		Use:                    true,
		BoolLiteralExpressions: &rules.LinterBaseRule{Severity: "warn"},
	}}

	var states []string
	for _, issue := range lintFile(t, src, group, Options{}).issues {
		if issue.ID == rules.BoolLiteralExpressionsID {
			states = append(states, fixStateName(issue))
		}
	}

	want := "safe safe safe safe safe unsafe unsafe unsafe unsafe safe"
	if got := strings.Join(states, " "); got != want {
		t.Fatalf("fix states:\n got  %s\n want %s", got, want)
	}
}

// typeCheck fails the test when src, a file without imports, does not compile.
func typeCheck(t *testing.T, src string) {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", src, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if _, err := (&types.Config{}).Check("sample", fset, []*ast.File{file}, nil); err != nil {
		t.Fatalf("a safe fix produced code that does not compile: %v\n%s", err, src)
	}
}

// A safe fix must never break the build. !x, && and || have the type of their operands,
// which may be a named bool type, and a variable is in scope only after the statement that
// declares it: flag := flag == true reads the outer flag.
func TestBoolLiteralExpressions_SafeFixesAlwaysCompile(t *testing.T) {
	src := `package sample

type B bool

func NamedNot(b B) bool       { return !b == true }
func NamedAnd(a, b B) bool    { return (a && b) == true }
func NamedVar(a B) bool       { c := !a; return c == true }
func MixedAnd(a B, x int) bool { return (a && x > 0) == true }

func SelfShadow(flag any) bool {
	{
		flag := flag == true
		return flag
	}
}

func IfInit(x any) {
	if x := x == true; x {
	}
}

func Plain(p bool, q int) bool {
	r := !p && q > 1
	return (!p || q < 0) == true && r == false
}
`
	group := rules.LinterRulesGroup{Correctness: &rules.CorrectnessRulesGroup{
		Use:                    true,
		BoolLiteralExpressions: &rules.LinterBaseRule{Severity: "warn"},
	}}

	var states []string
	for _, issue := range lintFile(t, src, group, Options{}).issues {
		states = append(states, fixStateName(issue))
	}

	want := "unsafe unsafe unsafe unsafe safe safe"
	if got := strings.Join(states, " "); got != want {
		t.Fatalf("fix states:\n got  %s\n want %s", got, want)
	}

	typeCheck(t, lintFile(t, src, group, Options{Write: true}).src)
}

// The pronoun I is always capitalized: lowercasing it is wrong.
func TestErrorStringFormat_KeepsThePronounI(t *testing.T) {
	src := `package sample

import "errors"

func A() error { return errors.New("I can't open it") }
func B() error { return errors.New("I failed") }
func C() error { return errors.New("I’m stuck") }
func D() error { return errors.New("Invalid input") }
`
	got := messages(lintFile(t, src, errorRules(false, true), Options{}).issues, rules.ErrorStringFormatID)
	if len(got) != 1 || !strings.Contains(got[0], "Invalid input") {
		t.Fatalf("only \"Invalid input\" should be reported, got %q", got)
	}
}

// A method with a pointer receiver takes the variable's address implicitly, so it cannot
// become a constant.
func TestAlwaysPreferConst_MethodCallsMayMutate(t *testing.T) {
	src := `package sample

type C int

func (c *C) Inc() { *c++ }

var counter C = 1

var untouched = 2

var _ = 3 // a compile-time check, not a variable

func Bump() int {
	var _ = 4
	local := C(1)
	local.Inc()
	counter.Inc()
	return untouched
}
`
	group := rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use:               true,
		AlwaysPreferConst: &rules.LinterBaseRule{Severity: "warn"},
	}}

	got := messages(lintFile(t, src, group, Options{}).issues, rules.AlwaysPreferConstID)
	if len(got) != 1 || !strings.Contains(got[0], `"untouched"`) {
		t.Fatalf("only untouched should be reported, got %q", got)
	}
}

// Read-only runs skip comments in files without a suppression marker. A run that writes must
// still parse them, or the rewritten file loses every comment.
func TestWriteKeepsCommentsInFilesWithoutSuppressions(t *testing.T) {
	src := `// Package sample has comments.
package sample

// Count counts.
func Count(n int) int {
	n += 1 // bump
	return n
}
`
	group := rules.LinterRulesGroup{Style: &rules.StyleRulesGroup{
		Use:          true,
		PreferIncDec: &rules.LinterBaseRule{Severity: "warn"},
	}}

	got := lintFile(t, src, group, Options{Write: true}).src
	for _, want := range []string{"// Package sample has comments.", "// Count counts.", "n++ // bump"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after --write:\n%s", want, got)
		}
	}
}

// Files for different platforms may each declare a package-level variable. A change to the
// windows one says nothing about the linux one, which no build ever changes.
func TestAlwaysPreferConst_ChangesResolveToTheirOwnFile(t *testing.T) {
	dir := t.TempDir()

	files := map[string]string{
		"a_linux.go":   "package sample\n\nvar mode = 1\n",
		"b_windows.go": "package sample\n\nvar mode int\n\nfunc set() { mode = 2 }\n",
	}

	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	group := rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use:               true,
		AlwaysPreferConst: &rules.LinterBaseRule{Severity: "warn"},
	}}
	cfg := &rules.LinterOptions{Linter: rules.LinterRules{Use: true, Rules: group, Issues: &rules.LinterIssuesOptions{}}}

	issues, err := New(cfg, Options{}).ProcessPath(dir)
	if err != nil {
		t.Fatalf("ProcessPath: %v", err)
	}

	got := messages(issues, rules.AlwaysPreferConstID)
	if len(got) != 1 || !strings.Contains(got[0], `"mode"`) {
		t.Fatalf("the linux mode should be reported, got %q", got)
	}
}

// redundant-import-alias removed `foo1 ".../foo1"` as a safe fix, but that package declares
// `package foo`, so every foo1.X stopped compiling (found by the CI corpus in go-cmp). The
// fix is safe only for standard library packages known to be named after their path.
func TestRedundantImportAliasFixesOnlyKnownPackageNamesSafely(t *testing.T) {
	src := "package sample\n\nimport (\n\thttp \"net/http\"\n\tv2 \"math/rand/v2\"\n" +
		"\tfoo1 \"example.com/teststructs/foo1\"\n)\n\nvar _, _, _ = http.MethodGet, v2.Int, foo1.X\n"

	group := rules.LinterRulesGroup{Imports: &rules.ImportRulesGroup{
		Use: true, RedundantImportAlias: &rules.LinterBaseRule{Severity: "warn"},
	}}

	got := map[string]string{}
	for _, issue := range lintFile(t, src, group, Options{}).issues {
		got[rules.FormatMessage(issue)] = fixStateName(issue)
	}

	want := map[string]string{
		`import alias "http" is redundant for package "net/http"`:                     "safe",
		`import alias "foo1" is redundant for package "example.com/teststructs/foo1"`: "unsafe",
	}

	if !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	fixed := lintFile(t, src, group, Options{Write: true}).src
	kept := []string{"\t\"net/http\"\n", `v2 "math/rand/v2"`, `foo1 "example.com/teststructs/foo1"`}
	for _, line := range kept {
		if !strings.Contains(fixed, line) {
			t.Fatalf("--write must drop only the net/http alias, missing %q:\n%s", line, fixed)
		}
	}
}

// Moving a parameter used to pull others onto its line and leave blank lines behind.
func TestContextFirstParam_KeepsOneParameterPerLine(t *testing.T) {
	group := rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use:                    true,
		UseContextInFirstParam: &rules.LinterBaseRule{Severity: "warn"},
	}}

	src := "package sample\n\nimport \"context\"\n\nfunc F(\n\ta int,\n\tctx context.Context,\n\tnames ...string,\n) {\n}\n"
	want := "package sample\n\nimport \"context\"\n\nfunc F(\n\tctx context.Context,\n\ta int,\n\tnames ...string,\n) {\n}\n"

	if got := lintFile(t, src, group, Options{Write: true, Unsafe: true}).src; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

// max-func-lines compared the line count as an int16, so a function above 32767 lines passed
// and a limit above that flagged every function.
func TestMaxFuncLines_LargeNumbers(t *testing.T) {
	const lines = 40_000

	src := "package sample\n\nfunc long() {" + strings.Repeat("\n", lines-1) + "}\n"

	for limit, want := range map[uint16]int{lines - 1: 1, lines: 0, 20: 1} {
		group := rules.LinterRulesGroup{Complexity: &rules.ComplexityRulesGroup{
			Use: true, MaxFuncLines: &rules.AnyMaxValueBasedRule{Severity: "warn", Max: &limit},
		}}

		if got := messages(lintFile(t, src, group, Options{}).issues, rules.MaxFuncLinesID); len(got) != want {
			t.Errorf("limit %d: got %q, want %d issues", limit, got, want)
		}
	}
}

// max-params with a limit of 0 flagged functions without parameters.
func TestMaxParams_LimitZero(t *testing.T) {
	limit := uint16(0)
	group := rules.LinterRulesGroup{BestPractices: &rules.BestPracticesRulesGroup{
		Use: true, MaxParams: &rules.AnyMaxValueBasedRule{Severity: "warn", Max: &limit},
	}}

	run := lintFile(t, "package sample\n\nfunc none() {}\n\nfunc one(a int) {}\n", group, Options{})

	want := []string{`function "one" has 1 parameters; limit is 0`}
	if got := messages(run.issues, rules.MaxParamsID); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
