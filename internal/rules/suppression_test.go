package rules

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func parseSuppressed(t *testing.T, src string) *Suppressions {
	t.Helper()

	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%v in\n%s", err, src)
	}

	return ParseSuppressions(file, fset, []byte(src))
}

func TestParseSuppressionsScope(t *testing.T) {
	t.Parallel()

	const mark = "@serenity-ignore max-params: why"

	type want struct {
		scope                  SuppressionScope
		line, column, from, to int
	}

	for name, tt := range map[string]struct {
		src  string
		want want
	}{
		"end of a line":       {"package a\nvar x = 1 // " + mark, want{ScopeLine, 2, 14, 2, 2}},
		"before code":         {"package a\n/* " + mark + " */ var x = 1\nvar y = 2", want{ScopeLine, 2, 4, 2, 2}},
		"ends before code":    {"package a\n/* " + mark + "\n\n*/ var x = 1\n", want{ScopeLine, 2, 4, 2, 4}},
		"function":            {"package a\n// " + mark + "\nfunc f() {\n\n}\n", want{ScopeBlock, 2, 4, 2, 5}},
		"indented":            {"package a\nfunc f() {\n\t// " + mark + "\n\t_ = []int{\n\t\t1,\n\t}\n}\n", want{ScopeBlock, 3, 5, 3, 6}},
		"with a directive":    {"package a\n// " + mark + "\n//go:noinline\nfunc f() {\n}\n", want{ScopeBlock, 2, 4, 2, 5}},
		"group of comments":   {"package a\n// one\n// " + mark + "\n// two\nfunc f() {\n}\n", want{ScopeBlock, 3, 4, 3, 6}},
		"block, then line":    {"package a\n/* " + mark + " */\n// two\nvar x = 1\n", want{ScopeBlock, 2, 4, 2, 4}},
		"block before code":   {"package a\n// " + mark + "\n/* two */ func f() {\n}\n", want{ScopeBlock, 2, 4, 2, 4}},
		"inside a block":      {"package a\n/*\n\t" + mark + "\n*/\nvar x = 1\n", want{ScopeBlock, 3, 2, 2, 5}},
		"field":               {"package a\ntype t struct {\n\t// " + mark + "\n\tf func(\n\t\tint,\n\t)\n\tg int\n}\n", want{ScopeBlock, 3, 5, 3, 6}},
		"element":             {"package a\nvar x = map[string][]int{\n\t// " + mark + "\n\t\"a\": {\n\t\t1,\n\t},\n\t\"b\": nil,\n}\n", want{ScopeBlock, 3, 5, 3, 6}},
		"argument":            {"package a\nvar x = f(\n\t// " + mark + "\n\tg(\n\t\t1),\n\t2)\n", want{ScopeBlock, 3, 5, 3, 5}},
		"chained call":        {"package a\nvar x = a.\n\t// " + mark + "\n\tB(1).\n\tC()\n", want{ScopeBlock, 3, 5, 3, 4}},
		"closing brace":       {"package a\nfunc f() {\n\t// " + mark + "\n}\n", want{ScopeBlock, 3, 5, 3, 4}},
		"package clause":      {"// " + mark + "\npackage a\n", want{ScopeBlock, 1, 4, 1, 2}},
		"blank line":          {"package a\n// " + mark + "\n\nvar x = 1\n", want{ScopeBlock, 2, 4, 2, 2}},
		"end of the file":     {"package a\n// " + mark, want{ScopeBlock, 2, 4, 2, 2}},
		"only comments":       {"package a\n// one\n// " + mark + "\n// two\n// three\n\nvar x = 1\n", want{ScopeBlock, 3, 4, 3, 5}},
		"windows line breaks": {"package a\r\n/*\r\n\r\n" + mark + " */\r\nfunc f() {\r\n}\r\n", want{ScopeBlock, 4, 1, 2, 6}},
		"windows, blank line": {"package a\r\n// " + mark + "\r\n\r\nvar x = 1\r\n", want{ScopeBlock, 2, 4, 2, 2}},
		"line directive":      {"package a\n//line b.go:100\nvar x = 1\n// " + mark + "\nvar y = 2\n", want{ScopeBlock, 4, 4, 4, 5}},
		"byte order mark":     {"\ufeffpackage a\n// " + mark + "\nvar y = 2\n", want{ScopeBlock, 2, 4, 2, 3}},
		"file":                {"// " + strings.Replace(mark, "ignore", "ignore-file", 1) + "\n\npackage a\n\nvar x = 1\n", want{ScopeFile, 1, 4, 1, 5}},
		"range":               {"package a\n// " + strings.Replace(mark, "ignore", "ignore-start", 1) + "\n\n// @serenity-ignore-end\nvar x = 1\n", want{ScopeRange, 2, 4, 2, 4}},
		"open range":          {"package a\n// " + strings.Replace(mark, "ignore", "ignore-start", 1) + "\n\nvar x = 1\n", want{ScopeRange, 2, 4, 2, 4}},
	} {
		sups := parseSuppressed(t, tt.src)
		if sups == nil || len(sups.List) != 1 {
			t.Errorf("%s: got %+v, want one suppression", name, sups)
			continue
		}

		s := sups.List[0]
		if got := (want{s.Scope, s.Line, s.Column, s.From, s.To}); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tt.want)
		}

		if s.Rule != "max-params" || s.Reason != "why" {
			t.Errorf("%s: got rule %q, reason %q", name, s.Rule, s.Reason)
		}
	}
}

func TestParseDirective(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]*directive{
		"// @serenity-ignore max-params: a: b":               {rules: []string{"max-params"}, reason: "a: b"},
		"//@serenity-ignore  max-params :  a  ":              {rules: []string{"max-params"}, reason: "a"},
		"// @serenity-ignore a,b , c: d":                     {rules: []string{"a", "b", "c"}, reason: "d"},
		"// @serenity-ignore a, , b,: d":                     {rules: []string{"a", "b"}, reason: "d"},
		"// @serenity-ignore a b: d":                         {rules: []string{"a"}},
		"// @serenity-ignore a -- d":                         {rules: []string{"a"}},
		"/* @serenity-ignore a: d */":                        {rules: []string{"a"}, reason: "d"},
		"/* @serenity-ignore a */":                           {rules: []string{"a"}},
		"/*\n * @serenity-ignore a: d\n * more\n */":         {rules: []string{"a"}, reason: "d"},
		"// @serenity-ignore":                                {},
		"// @serenity-ignore-end":                            {suffix: "-end"},
		"// @serenity-ignore-end a, b":                       {suffix: "-end", rules: []string{"a", "b"}},
		"//nolint:x // @serenity-ignore max-params: d":       {rules: []string{"max-params"}, reason: "d"},
		"// see @serenity-ignore-file max-params: d":         {suffix: "-file", rules: []string{"max-params"}, reason: "d"},
		"// see @serenity-ignore a: d":                       nil,
		"// see @serenity-ignore-end":                        nil,
		"// @serenity-ignored max-params: d":                 nil,
		"// `@serenity-ignore max-params: d`":                nil,
		`// "@serenity-ignore max-params: d"`:                nil,
		"// @serenity-ignore max-params: é // @serenity-end": {rules: []string{"max-params"}, reason: "é // @serenity-end"},

		"// @serenity-ignore a until 2027-03-01: d":        {rules: []string{"a"}, hasDay: true, day: "2027-03-01", reason: "d"},
		"// @serenity-ignore a, b  until\t2027-03-01 : d":  {rules: []string{"a", "b"}, hasDay: true, day: "2027-03-01", reason: "d"},
		"// @serenity-ignore a, until 2027-03-01: d":       {rules: []string{"a"}, hasDay: true, day: "2027-03-01", reason: "d"},
		"/* @serenity-ignore a until 2027-03-01*/":         {rules: []string{"a"}, hasDay: true, day: "2027-03-01"},
		"// @serenity-ignore a until 2027-03-01\r":         {rules: []string{"a"}, hasDay: true, day: "2027-03-01"},
		"// @serenity-ignore a until 2027-03-01 d":         {rules: []string{"a"}, hasDay: true, day: "2027-03-01"},
		"// @serenity-ignore a until the next one: d":      {rules: []string{"a"}, hasDay: true, day: "the next one", reason: "d"},
		"// @serenity-ignore a until 2027-03-01, b: d":     {rules: []string{"a"}, hasDay: true, day: "2027-03-01, b", reason: "d"},
		"// @serenity-ignore a until":                      {rules: []string{"a"}, hasDay: true},
		"// @serenity-ignore a until: d":                   {rules: []string{"a"}, hasDay: true, reason: "d"},
		"// @serenity-ignore until 2027-03-01: d":          {hasDay: true, day: "2027-03-01", reason: "d"},
		"// @serenity-ignore-end a until 2027-03-01":       {suffix: "-end", rules: []string{"a"}, hasDay: true, day: "2027-03-01"},
		"// @serenity-ignore a untilever 2027-03-01: d":    {rules: []string{"a"}},
		"// @serenity-ignore a: until 2027-03-01":          {rules: []string{"a"}, reason: "until 2027-03-01"},
		"// use @serenity-ignore until 2027-03-01: d":      nil,
		"// x @serenity-ignore max-params until 2027: d":   {rules: []string{"max-params"}, hasDay: true, day: "2027", reason: "d"},
		"/*\n@serenity-ignore a until 2027-03-01\n: d\n*/": {rules: []string{"a"}, hasDay: true, day: "2027-03-01"},
	} {
		got, ok := parseDirective(text)
		got.offset = 0

		if ok != (want != nil) || ok && !reflect.DeepEqual(got, *want) {
			t.Errorf("%s: got %+v, %t, want %+v", text, got, ok, want)
		}
	}
}

func TestClosestRule(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		"no-magic-number":  "no-magic-numbers",
		"noMagicNumbers":   "no-magic-numbers",
		"ambiguousReturns": "no-ambiguous-returns",
		"zzz":              "",
	} {
		if got := ClosestRule(name); got != want {
			t.Errorf("ClosestRule(%q) = %q, want %q", name, got, want)
		}
	}
}

// Whatever the comments say, reading them must not panic, and no range can be backwards.
func FuzzParseSuppressions(f *testing.F) {
	for _, src := range []string{
		"package a\n// @serenity-ignore max-params: x\nfunc f() {}",
		"package a\n/* @serenity-ignore-start a, max-params */ // @serenity-ignore-end max-params\r\n",
		"// @serenity-ignore-file no-empty-blocks:\npackage a /* @serenity-ignore a",
		"package a\nfunc f() { /*\r\n@serenity-ignore max-params:\r\n*/ x() }",
		"package a\n// @serenity-ignore-start max-params until 2027-03-01: x\n// @serenity-ignore-end until 1-1-1",
	} {
		f.Add(src)
	}

	f.Fuzz(func(t *testing.T, src string) {
		fset := token.NewFileSet()

		file, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return
		}

		sups := ParseSuppressions(file, fset, []byte(src))
		if sups == nil {
			return
		}

		for _, s := range sups.List {
			if s.From < 1 || s.To < s.From || s.Line < s.From && s.Scope != ScopeFile || s.open && s.Scope != ScopeRange {
				t.Fatalf("bad suppression %+v in %q", s, src)
			}
		}

		var issues []Issue
		for _, s := range sups.List {
			issues = append(issues, Issue{ID: s.id, Line: uint32(s.From)})
		}

		SortByPosition(issues)

		today := ParseDay("2027-03-02")

		for _, issue := range sups.Apply("a.go", issues, today) {
			if issue.Line < 1 || issue.Column < 1 {
				t.Fatalf("bad issue %+v in %q", issue, src)
			}
		}

		if !sups.Days.Has(today) {
			t.Fatalf("today is not in %+v for %q", sups.Days, src)
		}
	})
}

func BenchmarkParseSuppressions(b *testing.B) {
	src := "package a\n" + strings.Repeat("// @serenity-ignore max-params: why\nfunc f(a int) {\n\tif a > 1 {\n\t\tf(2)\n\t}\n}\n\n", 200)
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "a.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		b.Fatal(err)
	}

	for name, f := range map[string]*ast.File{"200": file, "none": {Package: file.Package, Name: file.Name, Decls: file.Decls}} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				ParseSuppressions(f, fset, []byte(src))
			}
		})
	}
}

// Apply compares an issue only with the suppressions around it. Here it must agree with
// comparing it with all of them, for suppressions that nest, overlap and touch.
func TestApplyComparesWithEverySuppressionThatMatters(t *testing.T) {
	t.Parallel()

	comments := []string{
		"// @serenity-ignore max-params: why",
		"// @serenity-ignore max-params, no-magic-numbers: why",
		"// @serenity-ignore-start max-params: why",
		"// @serenity-ignore-start no-magic-numbers: why",
		"// @serenity-ignore-end",
		"// @serenity-ignore-end max-params",
		"var a = 1 // @serenity-ignore no-magic-numbers: why",
		"var b = []int{\n\t1,\n\t2,\n}",
		"func f() {\n\t// @serenity-ignore max-params: why\n\tif true {\n\t\tg()\n\t}\n}",
		"",
	}
	ids := []uint16{lintRules()["max-params"], lintRules()["no-magic-numbers"], lintRules()["no-empty-blocks"]}
	rng := rand.New(rand.NewPCG(1, 2))

	for range 300 {
		src := "package a\n"
		if rng.IntN(3) == 0 {
			src = "// @serenity-ignore-file max-params: why\n\n" + src
		}

		for range rng.IntN(20) {
			src += comments[rng.IntN(len(comments))] + "\n"
		}

		sups := parseSuppressed(t, src)
		if sups == nil {
			continue
		}

		var issues, want []Issue

		for line := range strings.Count(src, "\n") + 2 { // from 0, an issue without a line
			for _, id := range ids {
				issue := Issue{ID: id, Line: uint32(line)}
				issues = append(issues, issue)

				if !sups.Covers(id, line) {
					want = append(want, issue)
				}
			}
		}

		used := make([]bool, len(sups.List))

		for i := range used {
			used[i] = slices.ContainsFunc(issues, func(issue Issue) bool {
				return sups.List[i].covers(issue.ID, issue.LineNumber())
			})
		}

		if got := sups.dropCovered(issues); !slices.Equal(got, want) {
			t.Fatalf("kept %v, want %v in\n%s", got, want, src)
		}

		for i := range used {
			if sups.List[i].used != used[i] {
				t.Fatalf("used is %v for %+v in\n%s", sups.List[i].used, sups.List[i], src)
			}
		}
	}
}

// A comment above other comments covers no code, but it can cover an issue in them. Then only the names that
// cover none are wrong.
func TestApplyAboveComments(t *testing.T) {
	t.Parallel()

	const idle = `suppression covers no code; put it right above the code, without a blank line between them, or at the end of its line`

	long := Issue{ID: lintRules()["max-line-length"], Line: 3}

	for _, tt := range []struct {
		names  string
		issues []Issue
		want   []string
	}{
		{"max-line-length", []Issue{long}, nil},
		{"max-line-length, max-params", []Issue{long}, []string{"max-params"}},
		{"max-params, max-line-length", []Issue{long}, []string{"max-params"}},
		{"max-line-length, max-params", nil, []string{idle}},
	} {
		sups := parseSuppressed(t, "package a\n// @serenity-ignore "+tt.names+": why\n// a long comment\n\nvar x = 1\n")

		var got []string
		for _, issue := range sups.Apply("a.go", tt.issues, 0) {
			got = append(got, issue.ArgStr1)
		}

		if !slices.Equal(got, tt.want) {
			t.Errorf("%s, with %d issues: got %q, want %q", tt.names, len(tt.issues), got, tt.want)
		}
	}
}

// The day after the last one of a comment, there is an issue for it, as severe as the worst that it hides.
func TestApplyAfterTheLastDay(t *testing.T) {
	t.Parallel()

	const line = 3 // of the code

	params, numbers := lintRules()["max-params"], lintRules()["no-magic-numbers"]

	for _, tt := range []struct {
		comment    string
		severities map[uint16]Severity // of the issues below it
		want       string              // after 2027-03-01
	}{
		{"max-params until 2027-03-01: why", map[uint16]Severity{params: SeverityInfo}, "expired-suppression 0"},
		{"max-params until 2027-03-01: why", map[uint16]Severity{params: SeverityError}, "expired-suppression 2"},
		{"max-params until 2027-03-01: why", map[uint16]Severity{numbers: SeverityError}, "unused-suppression 1"},
		{"max-params: why", map[uint16]Severity{params: SeverityError}, ""},
		{
			"max-params, no-magic-numbers until 2027-03-01: why",
			map[uint16]Severity{params: SeverityWarn, numbers: SeverityError}, "expired-suppression 2",
		},
		{
			"no-magic-numbers, max-params until 2027-03-01: why",
			map[uint16]Severity{params: SeverityWarn, numbers: SeverityError}, "expired-suppression 2",
		},
		{
			"no-magic-numbers, max-params until 2027-03-01: why",
			map[uint16]Severity{params: SeverityWarn}, "expired-suppression 1, unused-suppression 1",
		},
		{
			"max-params until 2027-03-01",
			map[uint16]Severity{params: SeverityError}, "expired-suppression 2, invalid-suppression 1",
		},
	} {
		for _, today := range []string{"2027-02-28", "2027-03-01", "2027-03-02", "2030-01-01"} {
			sups := parseSuppressed(t, "package a\n// @serenity-ignore "+tt.comment+"\nfunc f() {}\n")

			// Nothing of a call is left for the next one.
			sups.Apply("a.go", []Issue{
				{ID: params, Line: line, Severity: SeverityError}, {ID: numbers, Line: line, Severity: SeverityError},
			}, 1)

			var issues []Issue
			for _, id := range slices.Sorted(maps.Keys(tt.severities)) {
				issues = append(issues, Issue{ID: id, Line: line, Severity: tt.severities[id]})
			}

			covered := 0

			for _, issue := range issues {
				if sups.Covers(issue.ID, line) {
					covered++
				}
			}

			var got []string

			for _, issue := range sups.Apply("a.go", issues, ParseDay(today)) {
				if name := GetRuleName(issue.ID); strings.HasSuffix(name, "-suppression") {
					got = append(got, fmt.Sprintf("%s %d", name, issue.Severity))
				}
			}

			slices.Sort(got)

			want := strings.Split(tt.want, ", ")
			if today <= "2027-03-01" {
				want = slices.DeleteFunc(want, func(issue string) bool { return strings.HasPrefix(issue, "expired") })
			}

			if strings.Join(got, ", ") != strings.Join(want, ", ") || sups.Hidden != covered {
				t.Errorf("%s on %s: got %q and %d hidden, want %q and %d", tt.comment, today, got, sups.Hidden, want, covered)
			}
		}
	}
}

// Days has the days with the same issues as today, and no other one.
func TestApplyTellsTheDays(t *testing.T) {
	t.Parallel()

	const days = 12

	first := ParseDay("2027-02-23")
	comment := func(rng *rand.Rand) string {
		text := "// @serenity-ignore" + []string{"", "-start"}[rng.IntN(2)] + " " +
			[]string{"max-params", "no-magic-numbers", "max-params, no-magic-numbers", "no-empty-blocks"}[rng.IntN(4)]
		if rng.IntN(4) > 0 {
			text += " until " + (first + Day(rng.IntN(days))).String()
		}

		return text + ": why\nvar x = 1\n"
	}

	rng := rand.New(rand.NewPCG(3, 4))

	for range 500 {
		src := "package a\n"
		for range rng.IntN(5) {
			src += comment(rng)
		}

		sups := parseSuppressed(t, src)
		if sups == nil {
			continue
		}

		var issues []Issue

		for line := range strings.Count(src, "\n") {
			for _, name := range []string{"max-params", "no-magic-numbers"} {
				if rng.IntN(3) > 0 {
					issues = append(issues, Issue{ID: lintRules()[name], Line: uint32(line + 1), Severity: Severity(rng.IntN(3))})
				}
			}
		}

		on := func(day Day) []Issue { return sups.Apply("a.go", slices.Clone(issues), day) }
		today := first + Day(rng.IntN(days))
		want := on(today)
		same := sups.Days

		for day := first - 2; day < first+days+2; day++ {
			if got := slices.Equal(on(day), want); got != same.Has(day) {
				t.Fatalf("the issues of %s are those of %s: %v, but the days are %s to %s, in\n%s", day, today, got, same.From, same.To, src)
			}
		}
	}
}

func BenchmarkApply(b *testing.B) {
	const count = 2000

	id := lintRules()["max-params"]
	sups := &Suppressions{}
	issues := make([]Issue, count)

	for i := range count {
		line := 2*i + 1
		sups.List = append(sups.List, Suppression{id: id, Reason: "why", Scope: ScopeLine, From: line, To: line})
		issues[i] = Issue{ID: id, Line: uint32(line)}
	}

	for b.Loop() {
		if left := sups.Apply("a.go", issues, 0); len(left) != 0 {
			b.Fatalf("%d issues left", len(left))
		}
	}
}
