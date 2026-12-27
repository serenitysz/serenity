package linter

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/utils"
)

const brokenSource = "package sample\n\nfunc Broken( {\n"

func magicNumbersConfig(caching bool) *rules.LinterOptions {
	cfg := &rules.LinterOptions{
		Linter: rules.LinterRules{
			Use: true,
			Rules: rules.LinterRulesGroup{
				BestPractices: &rules.BestPracticesRulesGroup{
					Use:            true,
					NoMagicNumbers: &rules.LinterBaseRule{Severity: "warn"},
				},
			},
			Issues: &rules.LinterIssuesOptions{},
		},
	}

	if caching {
		cfg.Performance = &rules.PerformanceOptions{Use: true, Caching: utils.Ptr(true)}
	}

	return cfg
}

// A file that does not parse must come back as a parse-error issue, in every code path,
// instead of being skipped with a warning and leaving the run green.
func TestProcessPath_ReportsParseErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		caching bool
		single  bool
	}{
		{name: "directory"},
		{name: "directory cached", caching: true},
		{name: "single file", single: true},
		{name: "single file cached", single: true, caching: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

			broken := filepath.Join(dir, "broken.go")
			if err := os.WriteFile(broken, []byte(brokenSource), 0o644); err != nil {
				t.Fatalf("write broken fixture: %v", err)
			}

			if err := os.WriteFile(filepath.Join(dir, "ok.go"), []byte("package sample\n\nfunc F() int { return 42 }\n"), 0o644); err != nil {
				t.Fatalf("write ok fixture: %v", err)
			}

			target := dir
			if tc.single {
				target = broken
			}

			// Run twice so the cached path is exercised on a warm cache too.
			for run := range 2 {
				issues, err := New(magicNumbersConfig(tc.caching), Options{}).ProcessPath(target)
				if err != nil {
					t.Fatalf("run %d: ProcessPath failed: %v", run, err)
				}

				parse := filterByID(issues, rules.ParseErrorID)
				if len(parse) == 0 {
					t.Fatalf("run %d: expected a parse-error issue, got %+v", run, issues)
				}

				p := parse[0]
				if p.Path != broken || p.Line != 3 || p.Column == 0 || p.Severity != rules.SeverityError {
					t.Fatalf("run %d: unexpected parse-error issue: %+v", run, p)
				}

				if !strings.Contains(rules.FormatMessage(p), "expected") {
					t.Fatalf("run %d: parse-error message lacks the parser's reason: %q", run, rules.FormatMessage(p))
				}

				if !tc.single && countIssuesByID(issues, rules.NoMagicNumbersID) != 1 {
					t.Fatalf("run %d: the valid file in the package must still be linted: %+v", run, issues)
				}
			}
		})
	}
}

// After --write rewrites a file, every issue left in it must still be reported and point at
// the file on disk. The fix adds an import, which shifts lines and, before the fix, shifted
// file.Decls under the AST walk so later declarations were skipped.
func TestProcessPath_WriteReportsPositionsOfRewrittenFile(t *testing.T) {
	withImport := `package sample

import "os"

func Open() error {
	_, err := os.Open("x")
	if err != nil {
		return err
	}
	return nil
}

func Magic() int { return 42 }
`

	withoutImport := `package sample

func Pass(err error) error {
	if err != nil {
		return err
	}
	return nil
}

func Magic() int { return 42 }
`

	for _, tc := range []struct {
		name    string
		src     string
		caching bool
	}{
		{"existing import uncached", withImport, false},
		{"existing import cached", withImport, true},
		{"no import uncached", withoutImport, false},
		{"no import cached", withoutImport, true},
	} {
		src, caching := tc.src, tc.caching

		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

			path := filepath.Join(dir, "sample.go")
			if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
				t.Fatalf("write fixture: %v", err)
			}

			cfg := magicNumbersConfig(caching)
			cfg.Linter.Rules.Errors = &rules.ErrorHandlingRulesGroup{
				Use:             true,
				ErrorNotWrapped: &rules.LinterBaseRule{Severity: "error"},
			}

			for _, target := range []string{dir, path} {
				if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
					t.Fatalf("reset fixture: %v", err)
				}

				// no-unwrapped-errors's fix changes error identity, so it needs --unsafe.
				issues, err := New(cfg, Options{Write: true, Unsafe: true}).ProcessPath(target)
				if err != nil {
					t.Fatalf("ProcessPath(%s) failed: %v", target, err)
				}

				if fixed := filterByID(issues, rules.NoUnwrappedErrorsID); len(fixed) != 1 || !fixed[0].WasFixed() {
					t.Fatalf("expected one fixed no-unwrapped-errors issue, got %+v", issues)
				}

				magic := filterByID(issues, rules.NoMagicNumbersID)
				if len(magic) != 1 {
					t.Fatalf("expected one magic number issue, got %+v", issues)
				}

				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read rewritten file: %v", err)
				}

				lines := strings.Split(string(data), "\n")
				got := lines[magic[0].Line-1]
				if !strings.Contains(got, "42") || int(magic[0].Column) > len(got) || got[magic[0].Column-1:magic[0].Column+1] != "42" {
					t.Fatalf("magic number issue at %d:%d points at %q in the rewritten file:\n%s",
						magic[0].Line, magic[0].Column, got, data)
				}
			}
		})
	}
}

func filterByID(issues []rules.Issue, id uint16) []rules.Issue {
	var out []rules.Issue

	for _, issue := range issues {
		if issue.ID == id {
			out = append(out, issue)
		}
	}

	return out
}

// A directory is walked as the go command walks ./...: it leaves out vendor, testdata, names
// starting with "." or "_", and nested modules, which are separate projects.
func TestProcessPath_WalksLikeGoPackagePatterns(t *testing.T) {
	const source = "package sample\n\nfunc F() int { return 42 }\n"

	for _, caching := range []bool{false, true} {
		dir := t.TempDir()
		t.Setenv("SERENITY_CACHE_DIR", t.TempDir())

		for _, name := range []string{
			"ok.go", "sub/ok.go", "_hidden.go", ".hidden.go",
			".work/a.go", "_build/a.go", "testdata/a.go", "vendor/a.go", "nested/a.go", "nested/go.mod",
		} {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		issues, err := New(magicNumbersConfig(caching), Options{}).ProcessPath(dir)
		if err != nil {
			t.Fatalf("ProcessPath failed: %v", err)
		}

		var got []string
		for _, issue := range issues {
			rel, _ := filepath.Rel(dir, issue.Path)
			got = append(got, filepath.ToSlash(rel))
		}

		slices.Sort(got)
		if strings.Join(got, " ") != "ok.go sub/ok.go" {
			t.Fatalf("caching=%v: linted %v, want only ok.go and sub/ok.go", caching, got)
		}

		// A directory named on the command line is linted even when the walk would skip it.
		issues, err = New(magicNumbersConfig(caching), Options{}).ProcessPath(filepath.Join(dir, "nested"))
		if err != nil || len(issues) != 1 {
			t.Fatalf("caching=%v: linting nested directly: %v, %+v", caching, err, issues)
		}
	}
}
