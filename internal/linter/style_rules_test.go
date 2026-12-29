package linter

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// written returns what a run that writes the safe fixes of a rule turns a file into, and its issues.
func written(t *testing.T, name string, set rules.RuleConfig, src string) (string, []rules.Issue) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}

	issues, err := New(newConfig(rules.RuleSet{name: &set}, false), Options{Write: true}).ProcessPath(path)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(got), issues
}

// Each style is what the others turn code into. In the table, code that stays the same has an issue without a
// fix, and code with nothing after it has no issue.
func TestStyles(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ rule, style, src, want string }{
		{"use-map-style", "make", "var a = map[string]int{}", "var a = make(map[string]int)"},
		{"use-map-style", "make", "var a = map[string]int{\n}", "var a = make(map[string]int)"},
		{"use-map-style", "make", "var a = make(map[string]int)", ""},
		{"use-map-style", "make", "var a = make(map[string]int, 0)", ""},
		{"use-map-style", "make", "var a = map[string]int{\"a\": 1}", ""},
		{"use-map-style", "make", "var a = &map[string]int{}", ""},
		{"use-map-style", "literal", "var a = make(map[string]int)", "var a = map[string]int{}"},
		{"use-map-style", "literal", "var a = make(map[string]int, 0)", "var a = map[string]int{}"},
		{"use-map-style", "literal", "var a = make(map[string]int, // none\n\t0)", "var a = make(map[string]int, // none\n\t0)"},
		{"use-map-style", "literal", "var a = make(map[string]int, 1)", ""},
		{"use-map-style", "literal", "var a = make(map[string]int, size)", ""},
		{"use-map-style", "literal", "var a = &map[string]int{}", ""},
		{"use-map-style", "literal", "var a = make([]int, 0)", ""},
		{"use-map-style", "literal", "func f(make func(int)) { make(0) }", ""},
		{"use-map-style", "literal", "func f() { defer make(map[string]int) }", ""},
		{"use-map-style", "make", "var a=map[string]int{ }\r\n\r\nvar b int", "var a=make(map[string]int)\r\n\r\nvar b int"},

		{"use-slice-style", "make", "var a = []int{}", "var a = make([]int, 0)"},
		{"use-slice-style", "make", "var a = make([]int, 0, 0)", ""},
		{"use-slice-style", "make", "var a = []int{1}", ""},
		{"use-slice-style", "make", "var a = [0]int{}", ""},
		{"use-slice-style", "make", "var a = [...]int{}", ""},
		{"use-slice-style", "make", "var a = &[]int{}", ""},
		{"use-slice-style", "make", "var a = map[string]int{}", ""},
		{"use-slice-style", "make", "func f(make int) []int { return []int{} }", ""},
		{"use-slice-style", "make", "func f() []int { return []int{} }\n\nfunc make() {}", ""},
		{"use-slice-style", "literal", "var a = make([]int, 0)", "var a = []int{}"},
		{"use-slice-style", "literal", "var a = make([]int, 0, 0)", "var a = []int{}"},
		{"use-slice-style", "literal", "var a = make([]int, 0, 1)", ""},
		{"use-slice-style", "literal", "var a = make([]int, 1)", ""},
		{"use-slice-style", "literal", "var a = &[]int{}", ""},
		{"use-slice-style", "literal", "func f() { go make([]int, 0) }", ""},
		{"use-slice-style", "literal", "var a=make( []int,0 )\r\n\r\nvar b int", "var a=[]int{}\r\n\r\nvar b int"},
		{"use-slice-style", "nil", "var a = []int{}", "var a = []int{}"},
		{"use-slice-style", "nil", "var a = make([]int, 0)", "var a = make([]int, 0)"},
		{"use-slice-style", "nil", "var a = make([]int, 0, 0)", "var a = make([]int, 0, 0)"},
		{"use-slice-style", "nil", "var a = make([]int, 0, 1)", ""},
		{"use-slice-style", "nil", "var a = []int{1}", ""},
		{"use-slice-style", "nil", "var a = &[]int{}", ""},
		{"use-slice-style", "nil", "var a = &([]int{})", ""},
		{"use-slice-style", "nil", "var a []int", ""},
		{"use-slice-style", "nil", "var a = []int(nil)", ""},

		{"use-param-type-style", "short", "func f(a int, b int) {}", "func f(a, b int) {}"},
		{"use-param-type-style", "short", "func f(a int,\n\tb int) {}", ""},
		{"use-param-type-style", "short", "func f(a, b int) (c int, d int) { return }", ""},
		{"use-param-type-style", "short", "func f( a int,b  int ){\r\n}", "func f( a,b  int ){\r\n}"},
		{"use-param-type-style", "full", "func f(a, b int) {}", "func f(a int, b int) {}"},
		{"use-param-type-style", "full", "func f( a,b  int ){\r\n}", "func f( a int,b  int ){\r\n}"},
		{"use-param-type-style", "full", "func f(a, b, c int, d int) {}", "func f(a int, b int, c int, d int) {}"},
		{"use-param-type-style", "full", "func f(a, b int, c, d string) {}", "func f(a int, b int, c string, d string) {}"},
		{"use-param-type-style", "full", "func f(a, b func(c, d int)) {}", "func f(a func(c int, d int), b func(c int, d int)) {}"},
		{"use-param-type-style", "full", "func f(a,\n\tb int) {}", "func f(a int,\n\tb int) {}"},
		{"use-param-type-style", "full", "func f(a, /* the last */ b int) {}", "func f(a int, /* the last */ b int) {}"},
		{"use-param-type-style", "full", "func f(a, b []*int /* or nil */) {}", "func f(a []*int, b []*int /* or nil */) {}"},
		{"use-param-type-style", "full", "func f(a, b [] /* or nil */ int) {}", "func f(a, b [] /* or nil */ int) {}"},
		{"use-param-type-style", "full", "func f(a, b struct {\n\tc int\n}) {\n}", "func f(a, b struct {\n\tc int\n}) {\n}"},
		{"use-param-type-style", "full", "func f(a int, b int) {}", ""},
		{"use-param-type-style", "full", "func f(int, int) {}", ""},
		{"use-param-type-style", "full", "func f(a ...int) (c, d int) { return }", ""},

		{"use-result-type-style", "short", "func f() (a int, b int) { return }", "func f() (a, b int) { return }"},
		{"use-result-type-style", "short", "func f() (a, b int, c int, err error) { return }", "func f() (a, b, c int, err error) { return }"},
		{"use-result-type-style", "short", "func f() (int, int) { return 1, 2 }", ""},
		{"use-result-type-style", "short", "func f(a int, b int) (c int, d string) { return }", ""},
		{"use-result-type-style", "short", "func f(a int, b int) {}", ""},
		{"use-result-type-style", "full", "func f() (a, b int) { return }", "func f() (a int, b int) { return }"},
		{"use-result-type-style", "full", "func f(a, b int) (c int, d int) { return }", ""},

		// This one has a single style.
		{"no-unused-receivers", "", "func ( t  *T )a(){\r\n}\r\n\r\ntype T int", "func ( *T )a(){\r\n}\r\n\r\ntype T int"},
		{"no-unused-receivers", "", "func (t (T)) a() {}\n\ntype T int", "func ((T)) a() {}\n\ntype T int"},
	} {
		src, want := "package p\n\n"+tt.src+"\n", "package p\n\n"+tt.want+"\n"
		if tt.want == "" {
			want = src
		}

		got, issues := written(t, tt.rule, rules.RuleConfig{Style: tt.style}, src)
		if got != want || (len(issues) == 0) != (tt.want == "") {
			t.Errorf("%s with %s: %d issues in\n%sgives\n%swant\n%s", tt.rule, tt.style, len(issues), src, got, want)
		}
	}
}

// All kinds of files, with every rule of this group on.
func TestStyleRules_Files(t *testing.T) {
	t.Parallel()

	set := rules.RuleSet{
		"use-map-style":            {Style: "make"},
		"use-slice-style":          {Style: "make"},
		"use-param-type-style":     {Style: "short"},
		"use-result-type-style":    {Style: "short"},
		"no-restricted-characters": {Characters: []string{"é"}},
		"use-string-patterns":      {Patterns: []rules.TextPattern{{In: "println", Pattern: "^[a-z]"}}},
	}

	for _, name := range []string{
		"no-unused-receivers", "no-flag-params", "no-param-reassign", "no-nested-structs", "no-multiline-if-init",
		"no-padded-blocks", "no-duplicate-imports",
	} {
		set[name] = &rules.RuleConfig{}
	}

	for name, tt := range map[string]struct {
		src  string
		want []string
	}{
		"only a package":   {"package p", nil},
		"only comments":    {"// Package p has no code.\npackage p // for now\n\n// Nothing.\n", nil},
		"byte order mark":  {"\ufeffpackage p\n\nfunc f(a int, b int) {}\n", []string{"3 use-param-type-style"}},
		"external tests":   {"package p_test\n\nimport . \"testing\"\n\nfunc TestA(t *T) {}\n", nil},
		"main and inits":   {"package main\n\nfunc init() {}\n\nfunc init() {\n\n\tprintln(\"A\")\n}\n\nfunc main() {}\n", []string{"5 no-padded-blocks", "7 use-string-patterns"}},
		"a line directive": {"package p\n\n//line a.y:50\nfunc f(n int) {\n\tn = 1\n}\n", []string{"5 no-param-reassign"}},
		"C code": {"//go:build cgo\n\npackage p\n\n// #include <stdio.h>\nimport \"C\"\n\n// #include <stdlib.h>\nimport \"C\"\n\n" +
			"func f(n int) []C.int {\n\tC.srand(C.uint(n))\n\n\treturn []C.int{}\n}\n", []string{"14 use-slice-style"}},
	} {
		issues, _ := lintSources(t, map[string]string{"a.go": tt.src}, newConfig(set, false), Options{})

		var got []string
		for _, issue := range issues {
			got = append(got, fmt.Sprint(issue.Line, " ", rules.GetRuleName(issue.ID)))
		}

		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

// Without a style there is nothing to ask for.
func TestStyles_Empty(t *testing.T) {
	t.Parallel()

	const src = "package p\n\nvar a, b = map[string]int{}, make([]int, 0)\n\nfunc f(a int, b int) (c, d int) { return }\n"

	for _, name := range []string{"use-map-style", "use-slice-style", "use-param-type-style", "use-result-type-style"} {
		if lines, messages := found(t, name, rules.RuleConfig{}, src); len(lines) > 0 {
			t.Errorf("%s: got %q", name, messages)
		}
	}
}

// Code that is not formatted, or with the line breaks of Windows, loses its empty lines and nothing else.
func TestNoPaddedBlocks_Blanks(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"several lines":      {"func f() {\n\n\n\n\tg()\n\n\n}", "func f() {\n\tg()\n}"},
		"blanks":             {"func f() {  \n \t \n\tg() \n\t\n}", "func f() {  \n\tg() \n}"},
		"Windows":            {"func f() {\r\n\r\n\tg()\r\n\r\n\r\n}", "func f() {\r\n\tg()\r\n}"},
		"Windows, no issue":  {"func f() {\r\n\tg()\r\n}", "func f() {\r\n\tg()\r\n}"},
		"code at the brace":  {"func f() { g()\n\n}", "func f() { g()\n}"},
		"brace at the code":  {"func f() {\n\n\tg() }", "func f() {\n\tg() }"},
		"a semicolon":        {"func f() {\n\n\tg();\n\n}", "func f() {\n\tg();\n}"},
		"one line":           {"func f() { g() }", "func f() { g() }"},
		"a comment, no code": {"func f() {\n\n\t// g()\n\n}", "func f() {\n\t// g()\n}"},
		"after a comment":    {"func f() { // a\n\n\n\tg()\n}", "func f() { // a\n\tg()\n}"},
		"Windows comment":    {"func f() {//\r\n\r\n\tg()\r\n}", "func f() {//\r\n\tg()\r\n}"},
		"nothing at all":     {"func f() {\n\n\n}", "func f() {\n\n\n}"},
		"a line directive":   {"func f() {\n\n//line b.go:5\n\tg()\n\n}", "func f() {\n//line b.go:5\n\tg()\n}"},
		"a raw string":       {"func f() {\n\n\tg(`\n\n`)\n\n}", "func f() {\n\tg(`\n\n`)\n}"},
	} {
		src, want := "package p\n\n"+tt.src+"\n", "package p\n\n"+tt.want+"\n"

		got, _ := written(t, "no-padded-blocks", rules.RuleConfig{}, src)
		if got != want {
			t.Errorf("%s: got\n%q\nwant\n%q", name, got, want)
		}

		if lines, _ := found(t, "no-padded-blocks", rules.RuleConfig{}, got); len(lines) > 0 {
			t.Errorf("%s: %q still has issues in the lines %v", name, got, lines)
		}
	}
}

func TestNoUnusedReceivers_Allow(t *testing.T) {
	t.Parallel()

	const src = `package p

type T struct{}

func (self T) A() {}
func (_self T) B() {}
func (T) C() {}
func (_ T) D() {}
func (t T) E() {}
func (this T) F() T { return this }
`

	for _, tt := range []struct {
		allow []any
		want  []uint32
	}{
		{nil, []uint32{5, 6, 9}},
		{[]any{}, []uint32{5, 6, 9}},
		{[]any{"^_"}, []uint32{5, 9}},
		{[]any{"self"}, []uint32{9}},
		{[]any{"^self$"}, []uint32{6, 9}},
		{[]any{"^_", "^t$"}, []uint32{5}},
		{[]any{"^this$", "^T$"}, []uint32{5, 6, 9}},
		{[]any{""}, nil},
	} {
		if got, _ := found(t, "no-unused-receivers", rules.RuleConfig{Allow: tt.allow}, src); !slices.Equal(got, tt.want) {
			t.Errorf("allow %q: got the lines %v, want %v", tt.allow, got, tt.want)
		}
	}
}

func TestNoRestrictedCharacters_Characters(t *testing.T) {
	t.Parallel()

	const src = `package pkg_a

var café = "ß"
var straße, user_name = 1, café
var __ = 1
`

	for _, tt := range []struct {
		characters []string
		want       []string
	}{
		{nil, nil},
		{[]string{}, nil},
		{[]string{"x", "É"}, nil},
		{[]string{"é"}, []string{`name "café" has "é", which is not allowed; use another name`}},
		{[]string{"ß", "é"}, []string{
			`name "café" has "é", which is not allowed; use another name`,
			`name "straße" has "ß", which is not allowed; use another name`,
		}},
		{[]string{"__"}, []string{`name "__" has "__", which is not allowed; use another name`}},
		{[]string{"_"}, []string{
			`name "pkg_a" has "_", which is not allowed; use another name`,
			`name "user_name" has "_", which is not allowed; use another name`,
			`name "__" has "_", which is not allowed; use another name`,
		}},
		// One issue per name is enough.
		{[]string{"s", "ß", "t"}, []string{
			`name "straße" has "s", which is not allowed; use another name`,
			`name "user_name" has "s", which is not allowed; use another name`,
		}},
	} {
		set := rules.RuleConfig{Characters: tt.characters}
		if _, got := found(t, "no-restricted-characters", set, src); !slices.Equal(got, tt.want) {
			t.Errorf("%q: got\n%s\nwant\n%s", tt.characters, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
		}
	}
}

func TestUseStringPatterns_Patterns(t *testing.T) {
	t.Parallel()

	const src = `package p

import (
	"fmt"
	text "example.com/a/templates"
)

func f(c client) {
	show("Hello", "world.")
	fmt.Errorf("Failed\n")
	c.Send(Mail{Subject: "Hi", Text: "Dear all"}, "")
	c.http.Send(&Mail{Subject: ` + "`raw`" + `})
	text.Parse("a", "{{ .Name }}")
	show()
	New[int]("one")
	pkg.New[int, string]("two")
	panic("x")
}
`

	const agreed = " is not as agreed: "

	for _, tt := range []struct {
		pattern rules.TextPattern
		want    []string
	}{
		{rules.TextPattern{In: "show", Pattern: "^[a-z]"}, []string{`the text for "show" has to match ^[a-z]`}},
		{rules.TextPattern{In: "show[0]", Pattern: "^[a-z]"}, []string{`the text for "show" has to match ^[a-z]`}},
		{rules.TextPattern{In: "show[1]", Pattern: "^[a-z]"}, nil},
		{rules.TextPattern{In: "show[1]", Not: `\.$`}, []string{`the text for "show" must not match \.$`}},
		{rules.TextPattern{In: "show[2]", Not: "."}, nil},
		{rules.TextPattern{In: "show", Pattern: "Hello", Not: "l+o"}, []string{`the text for "show" must not match l+o`}},
		{rules.TextPattern{In: "show", Pattern: "Bye", Not: "l+o"}, []string{`the text for "show" has to match Bye`}},
		{rules.TextPattern{In: "show, show[1]", Pattern: "^$", Message: "say nothing"}, []string{
			`the text for "show"` + agreed + "say nothing", `the text for "show"` + agreed + "say nothing",
		}},
		{rules.TextPattern{In: "fmt.Errorf", Not: `\n`, Message: "end\n\twithout a\r\nline  break"}, []string{
			`the text for "fmt.Errorf"` + agreed + "end without a line break",
		}},
		{rules.TextPattern{In: "Errorf", Not: "."}, nil},
		{rules.TextPattern{In: "log.Errorf, x.fmt", Not: "."}, nil},
		{rules.TextPattern{In: "c.Send[0].Subject", Pattern: "^H"}, nil},
		{rules.TextPattern{In: "c.Send[0].Text", Not: "all"}, []string{`the text for "c.Send" must not match all`}},
		{rules.TextPattern{In: "c.Send[0].To", Not: "."}, nil},
		{rules.TextPattern{In: "c.Send", Not: "."}, nil},
		{rules.TextPattern{In: "c.Send[1]", Pattern: "."}, []string{`the text for "c.Send" has to match .`}},
		{rules.TextPattern{In: "http.Send[0].Subject", Not: "^raw$"}, []string{`the text for "http.Send" must not match ^raw$`}},
		{rules.TextPattern{In: "templates.Parse[1]", Not: "Name"}, []string{`the text for "templates.Parse" must not match Name`}},
		{rules.TextPattern{In: "text.Parse[1]", Not: "Name"}, []string{`the text for "text.Parse" must not match Name`}},
		{rules.TextPattern{In: "New", Not: "."}, []string{`the text for "New" must not match .`}},
		{rules.TextPattern{In: "pkg.New", Not: "."}, []string{`the text for "pkg.New" must not match .`}},
	} {
		set := rules.RuleConfig{Patterns: []rules.TextPattern{tt.pattern}}
		if _, got := found(t, "use-string-patterns", set, src); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: got\n%s\nwant\n%s", tt.pattern, strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
		}
	}

	if lines, _ := found(t, "use-string-patterns", rules.RuleConfig{}, src); len(lines) > 0 {
		t.Errorf("without patterns: got the lines %v", lines)
	}

	both := rules.RuleConfig{Patterns: []rules.TextPattern{{In: "panic", Not: "x"}, {In: "show, panic", Pattern: "y"}}}
	if lines, _ := found(t, "use-string-patterns", both, src); !slices.Equal(lines, []uint32{9, 17, 17}) {
		t.Errorf("with two patterns for a function: got the lines %v", lines)
	}
}
