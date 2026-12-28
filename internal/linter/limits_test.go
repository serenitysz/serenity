package linter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// The numbers of the functions in testdata/numbers are those in their comments, which are worked out by hand from the
// definitions. A rule has no issue for a number that is not over its limit, so 0 and 1 look the same here.
func TestNumbers(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile("testdata/numbers/functions.go")
	if err != nil {
		t.Fatal(err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), "", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]map[string]string{} // by function and by name of the number

	for name, number := range map[string]string{
		"max-cyclomatic-complexity": "cyclomatic", "max-cognitive-complexity": "cognitive", "max-func-statements": "statements",
	} {
		_, messages := found(t, name, rules.RuleConfig{Max: new(uint16(1))}, string(src))
		for _, message := range messages {
			_, message, _ = strings.Cut(message, `"`)
			fn, message, _ := strings.Cut(message, `"`)
			digits := strings.FieldsFunc(message, func(r rune) bool { return r < '0' || r > '9' })

			if got[fn] == nil {
				got[fn] = map[string]string{}
			}

			got[fn][number] = digits[0]
		}
	}

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		for want := range strings.SplitSeq(strings.TrimSpace(fn.Doc.Text()), ", ") {
			number, value, _ := strings.Cut(want, " ")
			if has := got[fn.Name.Name][number]; has != value && (has != "" || value > "1") {
				t.Errorf("%s: the %s number is %q, want %s", fn.Name.Name, number, has, value)
			}
		}
	}
}

// A limit is the most that is fine, and the message of a file or of a function with one more has both numbers.
func TestLimits(t *testing.T) {
	t.Parallel()

	const branches = `package a

func f(items []int) (a, b, c int) {
	for _, item := range items {
		if item > 0 && item < 9 {
			switch item {
			case 1:
				a++
			}
		}
	}

	return
}
`

	for name, tt := range map[string]struct {
		src   string
		count uint16
		want  string // with a limit of one less
	}{
		"max-cognitive-complexity":  {branches, 7, `function "f" has a cognitive complexity of 7; limit is 6`},
		"max-cyclomatic-complexity": {branches, 5, `function "f" has a cyclomatic complexity of 5; limit is 4`},
		"max-func-statements":       {branches, 5, `function "f" has 5 statements; limit is 4`},
		"max-nesting":               {branches, 3, `control flow is nested too deeply; limit is 2, so return early or move this to a function`},
		"max-results":               {branches, 3, `function "f" has 3 results; limit is 2`},
		"max-file-lines":            {branches, 14, `file has 14 lines; limit is 13`},
		"max-exported-structs":      {"package a\n\ntype A struct{}\n\ntype B struct{}\n", 2, `file has 2 exported structs; limit is 1`},
		"no-repeated-strings": {
			"package a\n\nvar a = 1\n\nfunc f() bool { return b == \"one\" || c == \"one\" || d == \"one\" }\n",
			3, `string "one" is in this file 3 times; limit is 2, so make it a constant`,
		},
	} {
		if _, got := found(t, name, rules.RuleConfig{Max: new(tt.count)}, tt.src); got != nil {
			t.Errorf("%s: got %q with a limit of %d", name, got, tt.count)
		}

		if _, got := found(t, name, rules.RuleConfig{Max: new(tt.count - 1)}, tt.src); len(got) != 1 || got[0] != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// The lines of a file, those without comments, those without blank lines, and those without both.
func TestMaxFileLines_Skip(t *testing.T) {
	t.Parallel()

	skips := [][]string{nil, {"comments"}, {"blank-lines"}, {"comments", "blank-lines"}}

	for name, tt := range map[string]struct {
		src  string
		want [4]string
	}{
		"each kind":         {"package a\n\n// c\nvar b = 1 // d\n", [4]string{"4", "3", "3", "2"}},
		"no line feed":      {"package a\n\nvar b = 1\n\n// c", [4]string{"5", "4", "3", "2"}},
		"carriage returns":  {"package a\r\n\r\n// c\r\nvar b = 1 // d\r\n", [4]string{"4", "3", "3", "2"}},
		"long comment":      {"package a\n\n/*\n\nc\n*/\nvar b = 1\n", [4]string{"7", "3", "5", "2"}},
		"long, returns":     {"package a\r\n\r\n/*\r\n\r\nc\r\n*/\r\nvar b = 1\r\n", [4]string{"7", "3", "5", "2"}},
		"strings":           {"package a\n\nvar b = `\n// c\n\n/* d */\n` + \"/*\"\n", [4]string{"7", "7", "5", "5"}},
		"code around one":   {"package a\n/* c */ var b = 1\nvar c = /* d\n*/ 2\n", [4]string{"4", "4", "4", "4"}},
		"two in one line":   {"package a\n/* b */ /* c\n*/ // d\nvar e int\n", [4]string{"4", "2", "4", "2"}},
		"other line number": {"package a\n\n//line b.go:900\nvar b = 1\n", [4]string{"4", "3", "3", "2"}},
		"only spaces":       {"package a\n \t\n\t\nvar b = 1\n", [4]string{"4", "4", "2", "2"}},
		"not ASCII":         {"package é\n\n// 日本\nvar ü = \"日本\"\n", [4]string{"4", "3", "3", "2"}},
		"only a package":    {"\n\n\n// Package a does b.\npackage a\n", [4]string{"5", "4", "2", ""}},
	} {
		for i, skip := range skips {
			lines, got := found(t, "max-file-lines", rules.RuleConfig{Max: new(uint16(1)), Skip: skip}, tt.src)

			want := []string{fmt.Sprintf("file has %s lines%s; limit is 1", tt.want[i], [...]string{
				"", " without comments", " without blank lines", " without comments and blank lines",
			}[i])}
			if tt.want[i] == "" { // one is within the limit
				want = nil
			}

			if !slices.Equal(got, want) {
				t.Errorf("%s, without %v: got %q, want %q", name, skip, got, want)
			}

			if len(lines) > 0 && lines[0] != uint32(1+strings.Count(tt.src[:strings.Index(tt.src, "package")], "\n")) {
				t.Errorf("%s: the issue is at line %d", name, lines[0])
			}
		}
	}
}

func TestMinCommentDensity(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		src     string
		density uint16 // 100 for a file that the rule leaves alone
	}{
		"one third":         {"package a\n\n// c\nvar b = 1\n", 33},
		"carriage returns":  {"package a\r\n\r\n// c\r\nvar b = 1\r\n", 33},
		"both in a line":    {"package a // b\n\nvar c = 1\n", 50},
		"both in each line": {"package a // b\nvar c = 1 // d\n", 100},
		"none":              {"package a\n\nvar b = 1\n", 0},
		"in a string":       {"package a\n\nvar b = `\n// c\n`\n", 0},
		"most of it":        {"// a\n// b\n// c\npackage a\n\n// d\n// e\n// f\nvar g = 1\n", 75},
		"only imports":      {"package a\n\nimport \"os\"\n\nimport (\n\t_ \"io\"\n)\n", 100},
		"only a package":    {"package a\n", 100},
		"imports and a var": {"package a\n\nimport \"os\"\n\nvar _ = os.Args\n", 0},
	} {
		if tt.density > 0 {
			if _, got := found(t, "min-comment-density", rules.RuleConfig{Min: new(tt.density)}, tt.src); got != nil {
				t.Errorf("%s: got %q with a minimum of %d", name, got, tt.density)
			}
		}

		if tt.density < 100 {
			want := fmt.Sprintf("comment density is %d percent; at least %d expected", tt.density, tt.density+1)
			if _, got := found(t, "min-comment-density", rules.RuleConfig{Min: new(tt.density + 1)}, tt.src); len(got) != 1 || got[0] != want {
				t.Errorf("%s: got %q, want %q", name, got, want)
			}
		}
	}
}

// Each of the strings is in the file twice, so all that count are over a limit of 1.
func TestNoRepeatedStrings_Settings(t *testing.T) {
	t.Parallel()

	const src = `package a

func f(w io.Writer, log *slog.Logger) (string, error) {
	io.WriteString(w, "in write")
	io.WriteString(w, "in write")
	io.WriteString(w, message("in message"))
	io.WriteString(w, message("in message"))
	http.Handle("in handle", func() { serve("in serve") })
	http.Handle("in handle", func() { serve("in serve") })
	io.WriteString(w, "in both")
	log.Info("in log")
	log.Info("in log")
	log.With("in chain").Info("in chain")
	client.Get("in get").Body("in body")
	client.Get("in get").Body("in body")

	return Text("in type") + Text("in type") + "in both", errors[Text]("in generic", "in generic")
}
`

	for name, tt := range map[string]struct {
		set  rules.RuleConfig
		want []string
	}{
		"nothing": {rules.RuleConfig{}, []string{
			"in write", "in message", "in handle", "in serve", "in both", "in get", "in body", "in type", "in generic",
		}},
		"an empty list": {rules.RuleConfig{Allow: []any{}, AllowIn: []string{}}, []string{
			"in write", "in message", "in handle", "in serve", "in both", "in get", "in body", "in type", "in generic",
		}},
		"strings": {rules.RuleConfig{Allow: []any{"in write", "in", "in message ", "IN SERVE", "in both"}}, []string{
			"in message", "in handle", "in serve", "in get", "in body", "in type", "in generic",
		}},
		"a function": {rules.RuleConfig{AllowIn: []string{`^io\.WriteString$`}}, []string{
			"in message", "in handle", "in serve", "in get", "in body", "in type", "in generic",
		}},
		"a function of the package": {rules.RuleConfig{AllowIn: []string{"^message$", "^errors$"}}, []string{
			"in write", "in handle", "in serve", "in both", "in get", "in body", "in type",
		}},
		"a method": {rules.RuleConfig{AllowIn: []string{`\.Body$`}}, []string{
			"in write", "in message", "in handle", "in serve", "in both", "in get", "in type", "in generic",
		}},
		"what a method returns": {rules.RuleConfig{AllowIn: []string{`^client\.Get$`}}, []string{
			"in write", "in message", "in handle", "in serve", "in both", "in type", "in generic",
		}},
		"the function around": {rules.RuleConfig{AllowIn: []string{`^http\.Handle$`}}, []string{
			"in write", "in message", "in serve", "in both", "in get", "in body", "in type", "in generic",
		}},
		"a type": {rules.RuleConfig{AllowIn: []string{"^Text$"}}, []string{
			"in write", "in message", "in handle", "in serve", "in both", "in get", "in body", "in generic",
		}},
		"any call": {rules.RuleConfig{AllowIn: []string{"."}}, nil},
	} {
		tt.set.Max = new(uint16(1))

		_, messages := found(t, "no-repeated-strings", tt.set, src)

		var got []string
		for _, message := range messages {
			got = append(got, strings.Split(message, `"`)[1])
		}

		slices.Sort(tt.want)

		if slices.Sort(got); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got  %q\nwant %q", name, got, tt.want)
		}
	}
}
