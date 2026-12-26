package linter

import (
	"bytes"
	"go/format"
	"go/parser"
	"go/token"
	"slices"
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
	cfg := &rules.LinterOptions{Linter: rules.LinterRules{Use: true, Rules: rules.LinterRulesGroup{
		Style: &rules.StyleRulesGroup{Use: true, PreferIncDec: &rules.LinterBaseRule{Severity: "warn"}},
		BestPractices: &rules.BestPracticesRulesGroup{
			Use:               true,
			AlwaysPreferConst: &rules.LinterBaseRule{Severity: "warn"},
		},
	}}}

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
