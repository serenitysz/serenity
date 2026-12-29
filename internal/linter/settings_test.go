package linter

import (
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// linesWith are the lines of the issues that a rule should have with some settings.
type linesWith struct {
	set  rules.RuleConfig
	want []uint32
}

func checkLines(t *testing.T, rule, src string, tests []linesWith) {
	t.Helper()

	for _, tt := range tests {
		if got, _ := found(t, rule, tt.set, src); !slices.Equal(got, tt.want) {
			t.Errorf("%+v: got the lines %v, want %v", tt.set, got, tt.want)
		}
	}
}

func TestMaxLineLength_TabWidth(t *testing.T) {
	// With tabs of 4 characters, line 5 has 20 of them, and the lines around it have 21.
	const src = "package p\n\nfunc f(a int) {\n\tif a > 0 { // 789\n\t\ta = 5 // 789\n\t\ta = 50 // 789\n\t}\n}\n"

	limit := func(n, tabWidth uint16) rules.RuleConfig {
		return rules.RuleConfig{Max: &n, TabWidth: &tabWidth}
	}

	checkLines(t, "max-line-length", src, []linesWith{
		{rules.RuleConfig{Max: new(uint16(17))}, []uint32{4}},
		{limit(17, 1), []uint32{4}},
		{limit(18, 1), nil},
		{limit(20, 4), []uint32{4, 6}},
		{limit(21, 4), nil},
		{limit(2, 9), []uint32{1, 3, 4, 5, 6, 7}}, // no tab fits
	})
}

func TestMaxLineLength_Allow(t *testing.T) {
	const src = `package p

var a = 1 // see http://example.com
var b = 1 // see https://example.com
var c = 1 // see example.com
	var page = "https://example.com"
`

	set := func(allow ...any) rules.RuleConfig { return rules.RuleConfig{Max: new(uint16(20)), Allow: allow} }

	checkLines(t, "max-line-length", src, []linesWith{
		{set(), []uint32{3, 4, 5, 6}},
		{set("https://"), []uint32{3, 5}},
		{set("https?://"), []uint32{5}},
		{set("^var", "page"), nil},
		{set("^page", "com$", "Example"), []uint32{6}},
		{set("\t"), []uint32{3, 4, 5}}, // the whole line is matched
		{set("example.com$"), []uint32{6}},
	})
}

func TestMaxFuncLines_Skip(t *testing.T) {
	// It has 16 lines: 6 with comments and nothing else, 3 without anything, and 7 with code. One that is blank
	// is so in a string too, as in max-file-lines.
	const src = `package p

func f() string {
	// One, and a blank line.

	/* Two,
	   three
	   and four. */
	a := 1 // not this one
//line other.y:90
	b := /*line other.y:7:1*/ 2

	// Six.
	return "" /* nor
	these */ + ` + "`// text\n\n`" + `
}
`

	set := func(n uint16, skip ...string) rules.RuleConfig { return rules.RuleConfig{Max: &n, Skip: skip} }

	checkLines(t, "max-func-lines", src, []linesWith{
		{set(15), []uint32{3}},
		{set(16), nil},
		{set(12, "blank-lines"), []uint32{3}},
		{set(13, "blank-lines"), nil},
		{set(9, "comments"), []uint32{3}},
		{set(10, "comments"), nil},
		{set(6, "comments", "blank-lines"), []uint32{3}},
		{set(7, "comments", "blank-lines"), nil},
	})

	for want, skip := range map[string][]string{
		`function "f" has 16 lines; limit is 1`:                                 nil,
		`function "f" has 10 lines without comments; limit is 1`:                {"comments"},
		`function "f" has 7 lines without blank lines and comments; limit is 1`: {"blank-lines", "comments"},
	} {
		if _, got := found(t, "max-func-lines", set(1, skip...), src); !slices.Equal(got, []string{want}) {
			t.Errorf("skip %v: got %q, want %q", skip, got, want)
		}
	}
}

// The cases are those of max-file-lines, since skip means the same in both rules: all the lines of a function,
// those without comments, those without blank lines, and those without both.
func TestMaxFuncLines_SkipAsInFiles(t *testing.T) {
	skips := [][]string{nil, {"comments"}, {"blank-lines"}, {"comments", "blank-lines"}}

	for name, tt := range map[string]struct {
		body string
		want [4]uint16
	}{
		"each kind":         {"\n// c\nvar b = 1 // d\n", [4]uint16{5, 4, 4, 3}},
		"carriage returns":  {"\r\n// c\r\nvar b = 1 // d\r\n", [4]uint16{5, 4, 4, 3}},
		"long comment":      {"\n/*\n\nc\n*/\nvar b = 1\n", [4]uint16{8, 4, 6, 3}},
		"long, returns":     {"\r\n/*\r\n\r\nc\r\n*/\r\nvar b = 1\r\n", [4]uint16{8, 4, 6, 3}},
		"long, spaces":      {"\n/*\n \t\nc\n*/\nvar b = 1\n", [4]uint16{8, 4, 6, 3}},
		"long, after code":  {"var b = 1 /* c\n\n*/\n", [4]uint16{5, 3, 4, 3}},
		"between two":       {"// c\n\n/* d */\n\nvar b = 1\n", [4]uint16{7, 5, 5, 3}},
		"strings":           {"\nvar b = `\n// c\n\n/* d */\n` + \"/*\"\n", [4]uint16{8, 8, 6, 6}},
		"code around one":   {"/* c */ var b = 1\nvar c = /* d\n*/ 2\n", [4]uint16{5, 5, 5, 5}},
		"two in one line":   {"/* b */ /* c\n*/ // d\nvar e int\n", [4]uint16{5, 3, 5, 3}},
		"other line number": {"\n//line b.go:900\nvar b = 1\n", [4]uint16{5, 4, 4, 3}},
		"only spaces":       {" \t\n\t\nvar b = 1\n", [4]uint16{5, 5, 3, 3}},
		"not ASCII":         {"\n// 日本\nvar ü = \"日本\"\n", [4]uint16{5, 4, 4, 3}},
	} {
		t.Run(name, func(t *testing.T) {
			for i, skip := range skips {
				checkLines(t, "max-func-lines", "package p\n\nfunc f() {\n"+tt.body+"}\n", []linesWith{
					{rules.RuleConfig{Max: new(tt.want[i] - 1), Skip: skip}, []uint32{3}},
					{rules.RuleConfig{Max: new(tt.want[i]), Skip: skip}, nil},
				})
			}
		})
	}
}

func TestNoMagicNumbers_AllowIn(t *testing.T) {
	const src = `package p

func f(s *server) {
	time.Sleep(5)
	time.Sleep(5 * time.Second)
	Sleep(5)
	s.log.Info("retry", []int{5}, map[string]int{"after": 5}, -(5))
	s.log.Info("retry", count(5))
	count(s.log.Info(5))
	s.logger().Info(5)
	s.log.Info("retry", func() int { return 5 })
	(s.log.Info)("retry", 5)
	convert[int](5)
	convert[int, string](5)
	(func(int) {})(5)
	s.log.Info("retry")
	size := 5
	s.log.Info(list[5:])
	go s.log.Info(5)
	s.log.Infof("retry %d", 5)
}
`

	allowIn := func(functions ...string) rules.RuleConfig { return rules.RuleConfig{AllowIn: functions} }

	all := []uint32{4, 5, 6, 7, 7, 7, 8, 9, 10, 11, 12, 13, 14, 15, 17, 18, 19, 20}
	without := func(lines ...uint32) []uint32 {
		return slices.DeleteFunc(slices.Clone(all), func(line uint32) bool { return slices.Contains(lines, line) })
	}

	checkLines(t, "no-magic-numbers", src, []linesWith{
		{allowIn(), all},
		{allowIn("Print"), all},
		{allowIn(`^time\.Sleep$`), without(4, 5)},
		{allowIn(`Sleep$`), without(4, 5, 6)},
		{allowIn("^Sleep$"), without(6)},
		{allowIn(`^s\.log\.Info$`), without(7, 9, 12, 18, 19)},
		{allowIn(`\.Info$`), without(7, 9, 10, 12, 18, 19)},
		{allowIn(`^s\.log\.`), without(7, 9, 12, 18, 19, 20)},
		{allowIn("^count$"), without(8)},
		{allowIn("^convert$"), without(13, 14)},
		{allowIn("^$"), without(15)}, // a function without a name
		{rules.RuleConfig{AllowIn: []string{"."}, Allow: []any{5.0}}, nil},
	})
}

func TestNoDotImports_Allow(t *testing.T) {
	const src = `package p

import (
	. "fmt"
	. "example.com/a"
	. "example.com/a/b"
	. "example.com/ab"
)
`

	allow := func(paths ...any) rules.RuleConfig { return rules.RuleConfig{Allow: paths} }

	checkLines(t, "no-dot-imports", src, []linesWith{
		{allow(), []uint32{4, 5, 6, 7}},
		{allow("fmt", "example.com/a"), []uint32{6, 7}},
		{allow("example.com/a/..."), []uint32{4, 7}},
		{allow("example.com"), []uint32{4, 5, 6, 7}},
		{allow("std"), []uint32{5, 6, 7}},
		{allow("..."), nil},
	})
}

// The path that says the most about a package decides, wherever it is.
func TestNoRestrictedImports_Allow(t *testing.T) {
	const src = `package p

import (
	"fmt"
	"log"
	"log/slog"

	"example.com/me"
	"example.com/me/internal/store"
	"example.com/you"
	"golang.org/x/exp/slices"
)
`

	set := func(blocked []string, allow ...any) rules.RuleConfig {
		packages := rules.Imports{}
		for _, path := range blocked {
			packages[path] = ""
		}

		return rules.RuleConfig{Packages: packages, Allow: allow}
	}

	checkLines(t, "no-restricted-imports", src, []linesWith{
		{set([]string{"log/..."}), []uint32{5, 6}},
		{set([]string{"log/..."}, "log/slog"), []uint32{5}},
		{set([]string{"log/slog"}, "log/..."), []uint32{6}},
		{set([]string{"log/..."}, "log/..."), []uint32{5, 6}}, // blocked wins
		{set([]string{"log/slog"}, "log", "log/slog/x", "slog"), []uint32{6}},
		{set([]string{"..."}), []uint32{4, 5, 6, 8, 9, 10, 11}},
		{set([]string{"..."}, "std"), []uint32{8, 9, 10, 11}},
		{set([]string{"...", "log"}, "std", "example.com/me/..."), []uint32{5, 10, 11}},
		{set([]string{"std"}, "fmt"), []uint32{5, 6}},
		{set([]string{".../internal/...", "golang.org/x/.../slices"}, "example.com/..."), []uint32{9, 11}},
	})
}

func TestUseImportAliasPattern_Deny(t *testing.T) {
	const src = `package p

import (
	_ "a"
	. "a"
	"a"
	v1 "a"
	v1alpha1 "a"
	apiV1 "a"
)
`

	set := func(pattern string, deny ...string) rules.RuleConfig {
		return rules.RuleConfig{Pattern: pattern, Deny: deny}
	}

	checkLines(t, "use-import-alias-pattern", src, []linesWith{
		{set(""), []uint32{9}},
		{set("", `^v\d+$`), []uint32{7, 9}},
		{set("", `^v\d+$`, `^v\d+alpha\d+$`), []uint32{7, 8, 9}},
		{set(".", `^v\d+$`), []uint32{7}},
		{set(".", "V1"), []uint32{9}},
		{set(".", "^$", "^a$", "_"), nil},
	})

	const want = `import alias "v1" for package "a" is denied by the configured naming rule`
	if _, got := found(t, "use-import-alias-pattern", set(".", "^v1$"), src); !slices.Equal(got, []string{want}) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestUseContextFirst_Allow(t *testing.T) {
	const src = `package p

import "context"

func a(db *sql.DB, ctx context.Context) {}

func b(_, _ kind, ctx context.Context) {}

func c(db *sql.DB, k kind, ctx context.Context, name string) {}

func d(db *sql.DB, name string, ctx context.Context) {}

func e(ks []kind, ctx context.Context) {}

func f(ctx context.Context, k kind, last context.Context) {}

func g(name string, k kind, ctx context.Context) {}

func h(db *sql.DB, ctx context.Context, name string, last context.Context) {}
`

	allow := func(types ...any) rules.RuleConfig { return rules.RuleConfig{Allow: types} }

	checkLines(t, "use-context-first", src, []linesWith{
		{allow(), []uint32{5, 7, 9, 11, 13, 15, 17, 19, 19}},
		{allow("*sql.DB"), []uint32{7, 9, 11, 13, 15, 17, 19}},
		{allow("sql.DB", "DB", "*kind"), []uint32{5, 7, 9, 11, 13, 15, 17, 19, 19}},
		{allow("*sql.DB", "kind"), []uint32{11, 13, 17, 19}},
		{allow("[]kind", "kind", "*sql.DB", "string"), nil},
	})
}

// What can come before the context stays there.
func TestUseContextFirst_AllowedStay(t *testing.T) {
	set := rules.RuleSet{"use-context-first": {Allow: []any{"*sql.DB"}}}

	for src, want := range map[string]string{
		"func f(db *sql.DB, name string, ctx context.Context) {}":       "func f(db *sql.DB, ctx context.Context, name string) {}",
		"func f(name string, db *sql.DB, ctx context.Context) {}":       "func f(ctx context.Context, name string, db *sql.DB) {}",
		"func f(a, b *sql.DB, n int, c, d context.Context) {}":          "func f(a, b *sql.DB, c, d context.Context, n int) {}",
		"func f(db *sql.DB, a ctx, n int, c context.Context) {}":        "func f(db *sql.DB, c context.Context, a ctx, n int) {}",
		"func f(t testing.TB, n int, db *sql.DB, c context.Context) {}": "func f(t testing.TB, c context.Context, n int, db *sql.DB) {}",
	} {
		const start = "package p\n\n"

		if got := lintFile(t, start+src+"\n", set, Options{Write: true, Unsafe: true}).src; got != start+want+"\n" {
			t.Errorf("%s\ngot  %s\nwant %s", src, strings.TrimPrefix(got, start), want)
		}
	}
}

func TestUseErrorStringFormat_Functions(t *testing.T) {
	const src = `package p

func f(err error, code int) error {
	fail("Not here.")
	status.Error(code, "Not here.")
	status.Error("Not here.", code)
	status.Errorf(code, "Not here.")
	status.New(code, 2, "Not here.")
	s.status.Error(code, "Not here.")
	Error("Not here.")
	fail(text("Not here."))
	fail(name, "of a file", "Not here.")
	fail()
	errors.New("This one.")
	errors.Newf("Not here.")
	return status.Error(code, "fine")
}
`

	functions := func(names ...string) rules.RuleConfig { return rules.RuleConfig{Functions: names} }

	checkLines(t, "use-error-string-format", src, []linesWith{
		{functions(), []uint32{14}},
		{functions("fail"), []uint32{4, 14}},
		{functions("status.Error"), []uint32{5, 6, 14}},
		{functions("Error"), []uint32{10, 14}},
		{functions("status", "rror", "status.", ".Error", "", "s.status.Error", "status.err"), []uint32{14}},
		{functions("errors.New", "errors.Newf"), []uint32{14, 15}}, // one issue each
	})

	const want = "package p\n\nvar err = status.Error(4, \"not here\")\n"
	if got := lintFile(t, "package p\n\nvar err = status.Error(4, \"Not here.\")\n", rules.RuleSet{
		"use-error-string-format": new(functions("status.Error")),
	}, Options{Write: true}).src; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// One fix is enough for a message, whatever is at its end: a second one would count as another issue.
func TestUseErrorStringFormat_OneFix(t *testing.T) {
	set := rules.RuleSet{"use-error-string-format": {}}

	for msg, want := range map[string]string{
		`"Done."`:                  `"done"`,
		`"Loading..."`:             `"loading..."`,
		`"Done!?!"`:                `"done!?"`,
		`"Done. \n \n"`:            `"done"`,
		`"Done:\n\n \n"`:           `"done"`,
		"`Done.\n \n\n`":           "`done`",
		`"Done.\n"`:                `"done"`,
		`"Version\nNegotiation\n"`: `"Version\nNegotiation"`,
		`"U.S.: no code. \n"`:      `"U.S.: no code"`,
		`"separated by ;\n"`:       `"separated by ;"`,
	} {
		const start, end = "package p\n\nvar err = errors.New(", ")\n"

		got := lintFile(t, start+msg+end, set, Options{Write: true})
		if got.src != start+want+end || len(got.issues) != 1 {
			t.Errorf("%s: got %d issues and %s, want one and %s", msg, len(got.issues), got.src[len(start):], want)
		}
	}
}
