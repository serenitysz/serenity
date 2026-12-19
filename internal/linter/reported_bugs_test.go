package linter

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
)

type lintRun struct {
	issues []rules.Issue
	src    string // the file after the run
}

func lintFile(t *testing.T, src string, group rules.LinterRulesGroup, write, unsafe bool) lintRun {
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

	issues, err := New(write, unsafe, cfg, 0, 0).ProcessPath(path)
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
		err = os.ErrClosed
		return err
	}
	return nil
}
`

	report := lintFile(t, src, errorRules(true, false), false, false)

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
	if run := lintFile(t, src, errorRules(true, false), true, false); run.src != src {
		t.Fatalf("--write without --unsafe changed the file:\n%s", run.src)
	}

	fixed := lintFile(t, src, errorRules(true, false), true, true).src

	if strings.Count(fixed, `fmt.Errorf("%w", err)`) != 1 || !strings.Contains(fixed, "\t\"fmt\"\n") {
		t.Fatalf("expected only the guarded return to be wrapped:\n%s", fixed)
	}

	for _, keep := range []string{"return true", "return n", "return ErrGone", "\treturn err\n}\n\nfunc guarded", "err = os.ErrClosed\n\t\treturn err"} {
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
		{"single import", "package sample\n\nimport \"os\"\n\nvar _ = os.Args\n", "import (\n\t\"os\"\n\t\"fmt\"\n)"},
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

			report := lintFile(t, src, errorRules(true, false), false, false)
			wrapped := lintFile(t, src, errorRules(true, false), true, true)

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
		run := lintFile(t, src, group, write, false)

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

	report := lintFile(t, src, errorRules(false, true), false, false)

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

	fixed := lintFile(t, src, errorRules(false, true), true, false).src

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

	if got := messages(lintFile(t, src, rule(nil), false, false).issues, rules.ExportedIdentifiersID); len(got) != 0 {
		t.Fatalf("without a pattern nothing should be flagged, got %q", got)
	}

	got := messages(lintFile(t, src, rule(utils.Ptr("^[A-Z][A-Za-z0-9]*$")), false, false).issues, rules.ExportedIdentifiersID)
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

	run := lintFile(t, src, group, false, false)

	if got := messages(run.issues, rules.PreferIncDecID); len(got) != 1 {
		t.Fatalf("expected only x += 1, got %q", got)
	}

	if got := messages(run.issues, rules.NoMagicNumbersID); len(got) != 1 || !strings.Contains(got[0], `"7"`) {
		t.Fatalf("expected only 7, got %q", got)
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

// The pronoun I is always capitalized: lowercasing it is wrong.
func TestErrorStringFormat_KeepsThePronounI(t *testing.T) {
	src := `package sample

import "errors"

func A() error { return errors.New("I can't open it") }
func B() error { return errors.New("I failed") }
func C() error { return errors.New("I’m stuck") }
func D() error { return errors.New("Invalid input") }
`
	got := messages(lintFile(t, src, errorRules(false, true), false, false).issues, rules.ErrorStringFormatID)
	if len(got) != 1 || !strings.Contains(got[0], "Invalid input") {
		t.Fatalf("only \"Invalid input\" should be reported, got %q", got)
	}
}
