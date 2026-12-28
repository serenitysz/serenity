package linter

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/serenitysz/serenity/internal/rules"
)

// modernRules are the rules about what a newer version of Go does better.
var modernRules = []string{
	"no-redundant-build-tags", "no-redundant-format", "no-redundant-test-main-exit", "use-any", "use-errors-new",
	"use-fmt-print", "use-new", "use-slices-concat", "use-slices-sort", "use-waitgroup-go",
}

// A rule about something that a version of Go brought says nothing of code for an older one.
func TestRulesForAVersionOfGo(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		minor int
		file  string
		code  string
	}{
		"no-redundant-build-tags": {17, "a.go", "//go:build linux\n// +build linux\n\npackage p\n"},
		"no-redundant-test-main-exit": {15, "a_test.go", "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" +
			"func TestMain(m *testing.M) { os.Exit(m.Run()) }\n"},
		"use-any":           {18, "a.go", "package p\n\nvar V interface{}\n"},
		"use-new":           {26, "a.go", "package p\n\nfunc f() *int {\n\tn := 1\n\treturn &n\n}\n"},
		"use-slices-concat": {22, "a.go", "package p\n\nfunc f(a, b []int) []int { return append(append([]int{}, a...), b...) }\n"},
		"use-slices-sort":   {21, "a.go", "package p\n\nimport \"sort\"\n\nfunc f(a []int) { sort.Ints(a) }\n"},
		"use-waitgroup-go": {25, "a.go", "package p\n\nimport \"sync\"\n\nfunc f(wg *sync.WaitGroup, g func()) {\n\twg.Add(1)\n" +
			"\tgo func() {\n\t\tdefer wg.Done()\n\t\tg()\n\t}()\n}\n"},
	} {
		for minor, want := range map[int]int{tt.minor - 1: 0, tt.minor: 1, 0: 1} {
			files := map[string]string{tt.file: tt.code}
			if minor > 0 {
				files["go.mod"] = fmt.Sprintf("module a\n\ngo 1.%d\n", minor)
			}

			if got := countIssues(t, newConfig(warn(name), false), Options{}, writeFiles(t, files)); got != want {
				t.Errorf("%s with Go 1.%d: got %d issues, want %d", name, minor, got, want)
			}
		}
	}
}

// A file can be for an older version of the language than its module.
func TestUseNew_TheVersionOfTheFile(t *testing.T) {
	t.Parallel()

	const code = "package p\n\nfunc f() *int {\n\tn := 1\n\treturn &n\n}\n"

	for line, want := range map[string]int{
		"": 1, "//go:build linux\n\n": 1, "//go:build go1.21\n\n": 0, "//go:build go1.25 && linux\n\n": 0, "//go:build go1.26\n\n": 1,
		"//go:build go1.21 || linux\n\n": 1,
	} {
		dir := writeFiles(t, map[string]string{"go.mod": "module a\n\ngo 1.26\n", "a.go": line + code})
		if got := countIssues(t, newConfig(warn("use-new"), false), Options{}, dir); got != want {
			t.Errorf("%q: got %d issues, want %d", line, got, want)
		}
	}
}

// A name of the language that another file of the package declares means something else.
func TestModernRules_NamesOfThePackage(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ code, other string }{
		"use-any":       {"package p\n\nvar V interface{}\n", "type any int"},
		"use-fmt-print": {"package p\n\nfunc f() { println(1) }\n", "func println(n int) {}"},
		"use-new":       {"package p\n\nfunc f() *int {\n\tn := 1\n\treturn &n\n}\n", "func new(n int) {}"},
		"use-slices-concat": {
			"package p\n\nfunc f(a, b []int) []int { return append(append([]int{}, a...), b...) }\n",
			"func append(a []int, b ...int) []int { return a }",
		},
	} {
		for other, want := range map[string]int{tt.other: 0, "func (t T) any() {}\n\ntype T struct{ println, append, new int }": 1} {
			src := map[string]string{"a.go": tt.code, "b.go": "package p\n\n" + other + "\n"}

			issues, _ := lintSources(t, src, newConfig(warn(name), false), Options{})
			if len(issues) != want {
				t.Errorf("%s, with %q in another file: got %d issues, want %d", name, other, len(issues), want)
			}
		}
	}
}

// The layout says nothing, in code that gofmt leaves as it is too.
func TestModernRules_OddLayouts(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ rule, src, want string }{
		"braces apart": {"use-any", "var v interface {\n}\n", "var v any\n"},
		"no arguments": {
			"use-fmt-print",
			"import (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc f() {\n\tprintln(\n\t)\n}\n",
			"import (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc f() {\n\tfmt.Fprintln(os.Stderr)\n}\n",
		},
		"an argument in a line": {
			"use-fmt-print",
			"import (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc f() {\n\tprintln(\n\t\t\"a\",\n\t)\n}\n",
			"import (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc f() {\n\tfmt.Fprintln(os.Stderr,\n\t\t\"a\",\n\t)\n}\n",
		},
		"the smaller element": {
			"use-slices-sort",
			"import \"sort\"\n\nfunc f(a []int) {\n\tsort.Slice(a, func(i, j int) bool {\n\t\treturn a[i] <\n\t\t\t(a[j])\n\t})\n}\n",
			"import \"sort\"\n\nfunc f(a []int) {\n\tsort.Slice(a, func(i, j int) bool {\n\t\treturn a[i] <\n\t\t\t(a[j])\n\t})\n}\n",
		},
		"the smaller element in a line of its own": {
			"use-slices-sort",
			"import \"sort\"\n\nfunc f(a []int) {\n\tsort.Slice(a, func(\n\t\ti, j int,\n\t) bool {\n\t\treturn (a[i] <\n\t\t\ta[j])\n\t})\n}\n",
			"import \"slices\"\n\nfunc f(a []int) {\n\tslices.Sort(a)\n}\n",
		},
		"lengths with a comment": {
			"use-slices-concat",
			"import \"slices\"\n\nvar _ = slices.Clip[[]int]\n\nfunc f(a, b []int) []int {\n\tall := make([]int, 0, // both\n" +
				"\t\tlen(a)+len(b))\n\tall = append(all, a...)\n\tall = append(all, b...)\n\treturn all\n}\n",
			"import \"slices\"\n\nvar _ = slices.Clip[[]int]\n\nfunc f(a, b []int) []int {\n\tall := make([]int, 0, // both\n" +
				"\t\tlen(a)+len(b))\n\tall = append(all, a...)\n\tall = append(all, b...)\n\treturn all\n}\n",
		},
	} {
		dir := writeFiles(t, map[string]string{"a.go": "package a\n\n" + tt.src})
		cfg := newConfig(warn(tt.rule), false)

		if got := countIssues(t, cfg, Options{}, dir); got != 1 {
			t.Errorf("%s: got %d issues", name, got)
		}

		countIssues(t, cfg, Options{Write: true, Unsafe: true}, dir)

		if got, _ := readText(t, filepath.Join(dir, "a.go")); got != "package a\n\n"+tt.want {
			t.Errorf("%s: got\n%s", name, got)
		}
	}
}

// A comment that suppresses an issue is no reason to say nothing: it would then cover no issue.
func TestModernRules_SuppressedInside(t *testing.T) {
	t.Parallel()

	for rule, code := range map[string]string{
		"use-any": "var v interface { // @serenity-ignore use-any: why\n}\n",
		"use-slices-concat": "func f(a, b []int) []int {\n\treturn append(append(make([]int, 0, // @serenity-ignore use-slices-concat: why\n" +
			"\t\tlen(a)+len(b)), a...), b...)\n}\n",
	} {
		dir := writeFiles(t, map[string]string{"a.go": "package a\n\n" + code})
		if got := countIssues(t, newConfig(warn(rule), false), Options{}, dir); got != 0 {
			t.Errorf("%s: got %d issues", rule, got)
		}
	}
}

// The parser takes much that does not compile, such as calls without their arguments.
func TestModernRules_CodeThatDoesNotCompile(t *testing.T) {
	t.Parallel()

	const head = `package a

import (
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"sort"
	"sync"
	"testing"
)

`

	for _, body := range []string{
		"fmt.Errorf(); fmt.Sprintf(); fmt.Sprint(); fmt.Printf(); fmt.Fprintf(); fmt.Appendf(nil); log.Printf(); errors.New()",
		"fmt.Errorf(1); fmt.Sprintf(nil); fmt.Fprintf(\"a\"); fmt.Fprintf(os.Stderr); fmt.Printf(`a`...); fmt.Errorf(\"a\"...)",
		"print((1)...); println(a, b...); println([]int{}...)",
		"sort.Slice(); sort.Sort(); sort.Strings(); sort.IsSorted(); sort.Sort(sort.StringSlice()); sort.Sort(sort.IntSlice(a, b))",
		"sort.Slice(a); sort.Slice(a, nil, 1); sort.Ints(a, b); sort.Strings(a...); sort.Slice(func(i, j int) bool { return a[i] < a[j] })",
		"sort.Slice(a, func() bool { return a[0] < a[1] }); sort.Slice(a, func(i, j int) { return a[i] < a[j] })",
		"sort.Slice(a, func(i, j int) bool {}); sort.Slice(a, func(i, j int) bool { return }); sort.Slice(a, func(i, j) bool { return i })",
		"sort.Slice(a, func(i, j int) bool { return a[i] < a[j], 1 }); sort.Sort(byRank()); sort.Sort(byRank(a, b))",
		"append(); append(a...); append(append(a...)...); append(append([]int{}, a...), b); append(append(nil, a...), b...)",
		"x := append(make([]int), a...); x = append(x, b...); return x",
		"x := append(make(), a...); x = append(x, b...); return x",
		"x := append(make([]int, 0, len()), a...); x = append(x, b...); return x",
		"x := append([...]int{}, a...); x = append(x, b...); return x",
		"var x = 1, 2; return &x",
		"var x int; return &x",
		"var x, y = 1; return &x, &y",
		"x, y := 1; return &x",
		"x := 1, 2; return &x",
		"x := new(); return &x",
		"f().x := 1; return &x",
		"var wg sync.WaitGroup; wg.Add(); go func() { defer wg.Done() }()",
		"var wg sync.WaitGroup; wg.Add(1, 2); go func() { defer wg.Done() }(); wg.Add(1); go func(n) { defer wg.Done(n) }()",
		"var wg sync.WaitGroup; wg.Add(1); go func() { defer wg.Done(1) }(a); wg.Add(1); go func() int {}()",
		"os.Exit()",
		"os.Exit(m.Run(), 1)",
		"os.Exit(m.Run(1))",
		"x := m.Run(), 1; os.Exit(x)",
		"x, y := m.Run(); os.Exit(x)",
		"t.Errorf(); t.Errorf(1, 2); testing.T.Errorf(t, \"a\")",
		"interface{}(); interface{}.x(); func(interface{}) {}()",
	} {
		body = strings.ReplaceAll(body, "; ", "\n\t")
		src := head + "func TestMain(m *testing.M) {\n\t" + body + "\n}\n\nfunc f(a, b []int, t *testing.T) {\n\t" + body + "\n}\n"

		if _, err := parser.ParseFile(token.NewFileSet(), "", src, parser.SkipObjectResolution); err != nil {
			t.Errorf("no rule sees this: %v\n%s", err, body)
		}

		dir := writeFiles(t, map[string]string{"a_test.go": src, "b.go": "package a\n\ntype byRank []int\n"})

		// What they find does not matter, as long as the fixes leave a file that the parser takes.
		for _, opts := range []Options{{}, {Write: true, Unsafe: true}} {
			if _, err := New(newConfig(warn(modernRules...), false), opts).ProcessPath(dir); err != nil {
				t.Errorf("%v\n%s", err, body)
			}
		}
	}
}

// The test program only knows the result of m.Run when TestMain returns right after it.
func TestNoRedundantTestMainExit_OtherForms(t *testing.T) {
	t.Parallel()

	for _, body := range []string{
		"os.Exit(1)",
		"os.Exit(run(m))",
		"os.Exit(1 + m.Run())",
		"os.Exit(func() int { return m.Run() }())",
		"defer os.Exit(m.Run())",
		"os.Exit(m.Run())\n\tpanic(1)",
		"if ok {\n\t\tos.Exit(m.Run())\n\t}",
		"for {\n\t\tos.Exit(m.Run())\n\t}",
		"code := m.Run()\n\tcode++\n\tos.Exit(code)",
		"code := m.Run()\n\tstop(&code)\n\tos.Exit(code)",
		"code := m.Run()\n\tdefer func() { stop(&code) }()\n\tos.Exit(code)",
		"code := run(m)\n\tos.Exit(code)",
		"code := 1\n\tif ok {\n\t\tcode = m.Run()\n\t}\n\tos.Exit(code)",
		"var code int\n\tos.Exit(code)",
		"os.Exit(ok2)",
		"m, n := n, m\n\tos.Exit(n.Exit())",
		"os := other{}\n\tos.Exit(m.Run())",
		"os.Exit(m.Stop())",
		"os.Exit(m.Run)",
		"log.Exit(m.Run())",
		"m.Run()",
		"return",
		"",
	} {
		src := "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\t" + body + "\n}\n"

		issues, _ := lintSources(t, map[string]string{"a_test.go": src}, newConfig(warn("no-redundant-test-main-exit"), false), Options{})
		if len(issues) > 0 {
			t.Errorf("%s: got %s", body, issueLines(issues))
		}
	}

	for _, head := range []string{
		"func TestMain(m *M) {", "func TestMain(m *testing.T) {", "func (t T) TestMain(m *testing.M) {", "func testMain(m *testing.M) {",
	} {
		src := "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n" + head + " os.Exit(m.Run()) }\n"

		issues, _ := lintSources(t, map[string]string{"a_test.go": src}, newConfig(warn("no-redundant-test-main-exit"), false), Options{})
		if len(issues) > 0 {
			t.Errorf("%s: got %s", head, issueLines(issues))
		}
	}
}

// What the go.mod says of the version of Go goes for all files.
func TestNoRedundantBuildTags_GoMod(t *testing.T) {
	t.Parallel()

	const byModule, byBoth = "go.mod says", "the file name and go.mod say"

	for _, tt := range []struct {
		mod, file, line string
		message         string // or "" without an issue
		left            string
		unsafe          bool
	}{
		{"1.21", "a.go", "go1.21", "remove this line: " + byModule + " it already", "", false},
		{"1.21.3", "a.go", "go1.4", "remove this line: " + byModule + " it already", "", false},
		{"1.21", "a.go", "go1.22", "", "go1.22", false},
		{"1.20", "a.go", "go1.18", "", "go1.18", false}, // an older Go builds that module too
		{"", "a.go", "go1.18", "", "go1.18", false},
		{"1.22", "a.go", "go1.21", "remove this line: " + byModule + " it already", "", true},
		{"1.25", "a.go", "go1.22", "remove this line: " + byModule + " it already", "", false},
		{"1.25", "a.go", "go1.18 || tinygo", "remove this line: " + byModule + " it already", "", false},
		{"1.25", "a.go", "go1.18 && !race", `write "//go:build !race": ` + byModule + " the rest already", "!race", true},
		{"1.25", "a.go", "go1.22 && !go1.26", `write "//go:build !go1.26": ` + byModule + " the rest already", "!go1.26", false},
		{"1.25", "a.go", "!go1.18", "", "!go1.18", false},
		{"1.25", "a.go", "go1.18 && !go1.20", "", "go1.18 && !go1.20", false},
		{"1.25", "a.go", "!go1.18 || linux", `write "//go:build linux": ` + byModule + " the rest already", "linux", false},
		{"1.25", "a.go", "go1.25.1", "", "go1.25.1", false},
		{"1.25", "a.go", "go1.x", "", "go1.x", false},
		{"1.25", "a.go", "go2.1", "", "go2.1", false},
		{"1.25", "a_linux.go", "linux && go1.23", "remove this line: " + byBoth + " it already", "", false},
		{"1.25", "a_linux.go", "go1.20 && linux && cgo", `write "//go:build cgo": ` + byBoth + " the rest already", "cgo", true},
		{"1.25", "a.go", "go1.18 &", "", "go1.18 &", false},
		{"1.25", "a.go", "go1.18\n//go:build linux", "", "go1.18\n//go:build linux", false},
		{"1.25", "a_linux.go", "linux && go1.26", `write "//go:build go1.26": the file name says the rest already`, "go1.26", false},
	} {
		files := map[string]string{tt.file: "//go:build " + tt.line + "\n\npackage p\n"}
		if tt.mod != "" {
			files["go.mod"] = "module a\n\ngo " + tt.mod + "\n"
		}

		dir := writeFiles(t, files)
		about := fmt.Sprintf("%s in %s, with Go %q", tt.line, tt.file, tt.mod)

		issues, err := New(newConfig(warn("no-redundant-build-tags"), false), Options{}).ProcessPath(dir)
		if err != nil {
			t.Fatal(err)
		}

		var got string
		for _, issue := range issues {
			got += rules.FormatMessage(issue)

			if issue.RequiresUnsafeFix() != tt.unsafe {
				t.Errorf("%s: the fix is unsafe: %v", about, !tt.unsafe)
			}
		}

		if got != tt.message {
			t.Errorf("%s: got %q, want %q", about, got, tt.message)
		}

		countIssues(t, newConfig(warn("no-redundant-build-tags"), false), Options{Write: true, Unsafe: true}, dir)

		want := "package p\n"
		if tt.left != "" {
			want = "//go:build " + tt.left + "\n\n" + want
		}

		if left, _ := readText(t, filepath.Join(dir, tt.file)); left != want {
			t.Errorf("%s: the fix leaves\n%s", about, left)
		}
	}
}

// Old lines stay as long as an older Go may read them, even when the new line asks for a later one.
func TestNoRedundantBuildTags_OldGo(t *testing.T) {
	t.Parallel()

	dir := writeFiles(t, map[string]string{
		"go.mod":       "module a\n\ngo 1.16\n",
		"a.go":         "//go:build go1.18\n// +build go1.18\n\npackage p\n",
		"b_windows.go": "//go:build windows\n// +build windows\n\npackage p\n",
	})

	if got := countIssues(t, newConfig(warn("no-redundant-build-tags"), false), Options{}, dir); got > 0 {
		t.Errorf("got %d issues", got)
	}
}

// Odd forms of the lines, which gofmt would write in another way.
func TestNoRedundantBuildTags_Unformatted(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"CRLF": {
			"// A license.\r\n\r\n//go:build windows\r\n// +build windows\r\n\r\npackage p\r\n",
			"// A license.\r\n\r\npackage p\r\n",
		},
		"CRLF, first": {"//go:build windows\r\n\r\npackage p\r\n", "package p\r\n"},
		"no blank line": {
			"// A license.\n//go:build windows\n// +build windows\npackage p\n", "// A license.\npackage p\n",
		},
		"below a license": {"// A license.\n//go:build windows\n\npackage p\n", "// A license.\n\npackage p\n"},
		"several blank lines": {
			"// A license.\n\n//go:build windows\n\n\npackage p\n", "// A license.\n\npackage p\n",
		},
		"what gofmt writes for a long line": {
			"//go:build windows || (cgo && !race)\n// +build error: expression too complex for // +build lines\n\npackage p\n",
			"package p\n",
		},
		"in a block": {"/*\n//go:build windows\n*/\n\npackage p\n", ""},
		"after the package clause": {
			"package p\n\n//go:build windows\n// +build windows\n", "",
		},
		"in the line of the package": {"package p //go:build windows\n", ""},
		"old line first":             {"// +build windows\n\n//go:build arm64\n\npackage p\n", ""},
		"nothing else":               {"//go:build windows\n// +build windows\n", ""},
	} {
		dir := writeFiles(t, map[string]string{"a_windows.go": tt.src})
		cfg := newConfig(warn("no-redundant-build-tags"), false)

		if countIssues(t, cfg, Options{Write: true}, dir); tt.want == "" {
			tt.want = tt.src
		}

		if got, err := os.ReadFile(filepath.Join(dir, "a_windows.go")); string(got) != tt.want {
			t.Errorf("%s: got %q, want %q (%v)", name, got, tt.want, err)
		}
	}
}

// After the fix, go builds a file for the same systems and with the same tags.
func TestNoRedundantBuildTags_BuildsTheSame(t *testing.T) {
	t.Parallel()

	files := map[string]string{"go.mod": "module a\n\ngo 1.25\n"}

	for i, line := range []string{
		"linux", "!linux", "amd64", "js && wasm", "linux && amd64", "linux || windows", "amd64 && !cgo", "!(linux && cgo)", "unix",
		"(linux && amd64) || (windows && arm64)", "(js && wasm) || linux", "(linux || cgo) && (amd64 || race)", "!linux && !go1.18",
		"go1.18", "!go1.18", "go1.18 && linux", "go1.27 || amd64", "go1.99 && linux", "!go1.18 || (windows && race)", "android || linux",
		"linux && !android", "!amd64 && !arm64 && race", "ignore", "(go1.18 && race) || (linux && go1.99)",
	} {
		for _, name := range []string{
			"a", "linux", "a_linux", "a_linux_test", "a_test_linux", "a_windows.pb", "a_amd64", "linux_amd64", "a_linux_amd64",
			"a_amd64_linux", "a_linux_amd64_test", "a_js", "a_wasm", "a_js_wasm", "a_unix", "a_android", "a_linux_", "a__linux", "test_linux",
			"a_linuxes", "a_amd64_arm64",
		} {
			for j, text := range []string{"//go:build " + line + "\n", "// License.\n\n//go:build " + line + "\n// +build " + line + "\n"} {
				files[fmt.Sprintf("%d%d/%s.go", i, j, name)] = text + "\npackage p\n"
			}
		}
	}

	dir := writeFiles(t, files)
	countIssues(t, newConfig(warn("no-redundant-build-tags"), false), Options{Write: true, Unsafe: true}, dir)

	fixed := 0

	for name, before := range files {
		after, _ := readText(t, filepath.Join(dir, filepath.FromSlash(name)))
		if after == before {
			continue
		}

		fixed++

		for _, system := range []string{"linux", "windows", "js", "android"} {
			for _, arch := range []string{"amd64", "arm64", "wasm"} {
				for _, tags := range [][]string{nil, {"linux", "race"}, {"arm64"}} {
					context := build.Default
					context.GOOS, context.GOARCH, context.BuildTags, context.CgoEnabled = system, arch, tags, tags == nil

					was, is := isBuilt(t, context, name, before), isBuilt(t, context, name, after)
					if was != is {
						t.Errorf("%s, for %s %s %v: built %v, and with the fix %v\n%s\n%s", name, system, arch, tags, was, is, before, after)
					}
				}
			}
		}
	}

	if fixed < 300 {
		t.Errorf("only %d files with a fix", fixed)
	}
}

// isBuilt reports whether go builds a file with that name and text.
func isBuilt(t *testing.T, context build.Context, name, text string) bool {
	t.Helper()

	context.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(text)), nil }

	is, err := context.MatchFile("p", filepath.Base(filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}

	return is
}

// standard has the packages of Go that compileError needs, which take a while to read.
var standard = struct {
	sync.Mutex
	types.Importer
}{Importer: importer.ForCompiler(token.NewFileSet(), "source", nil)}

// compileError returns the first error in a file that is a package of its own, or nil.
func compileError(src string) error {
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, "a.go", src, 0)
	if err == nil {
		standard.Lock()
		defer standard.Unlock()

		_, err = (&types.Config{Importer: standard.Importer}).Check("a", fset, []*ast.File{file}, nil)
	}

	if err != nil {
		return fmt.Errorf("it does not compile: %w", err)
	}

	return nil
}

// Two of these fixes in a file can need the same import, or each take one of the last uses of another away.
func TestModernFixesTogether(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct{ src, want string }{
		"the last uses of fmt": {
			`import "fmt"

func a() error { return fmt.Errorf("a") }

func b() string { return fmt.Sprintf("b") }
`, `import "errors"

func a() error { return errors.New("a") }

func b() string { return "b" }
`,
		},
		"another use of fmt": {
			`import "fmt"

func a() error { return fmt.Errorf("a") }

func b() { println("b") }
`, `import (
	"errors"
	"fmt"
	"os"
)

func a() error { return errors.New("a") }

func b() { fmt.Fprintln(os.Stderr, "b") }
`,
		},
		"one new import": {
			`import "sort"

func a(x, y []string) []string {
	sort.Strings(x)
	sort.Strings(y)

	all := append([]string{}, x...)
	all = append(all, y...)

	sort.Sort(sort.StringSlice(all))

	return all
}

func b(x, y []int) []int { return append(append([]int(nil), x...), y...) }
`, `import "slices"

func a(x, y []string) []string {
	slices.Sort(x)
	slices.Sort(y)

	all := slices.Concat(x, y)

	slices.Sort(all)

	return all
}

func b(x, y []int) []int { return slices.Concat(x, y) }
`,
		},
		"a use that stays": {
			`import "sort"

func a(x []string) {
	sort.Strings(x)
	sort.Slice(x, func(i, j int) bool { return len(x[i]) < len(x[j]) })
}
`, `import (
	"slices"
	"sort"
)

func a(x []string) {
	slices.Sort(x)
	sort.Slice(x, func(i, j int) bool { return len(x[i]) < len(x[j]) })
}
`,
		},
		"os": {
			`import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	println("start")
	os.Exit(m.Run())
}
`, `import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	fmt.Fprintln(os.Stderr, "start")
	m.Run()
}
`,
		},
		"inside each other": {
			`import (
	"fmt"
	"sync"
)

func a(wg *sync.WaitGroup, errs chan<- *error) {
	wg.Add(1)
	go func() {
		defer wg.Done()

		err := fmt.Errorf(fmt.Sprintf("a"))
		errs <- &err
	}()

	var v interface{} = map[string]interface{}{"a": interface{}(1)}
	println(v)
}
`, `import (
	"errors"
	"fmt"
	"os"
	"sync"
)

func a(wg *sync.WaitGroup, errs chan<- *error) {
	wg.Go(func() {
		errs <- new(errors.New("a"))
	})

	var v any = map[string]any{"a": any(1)}
	fmt.Fprintln(os.Stderr, v)
}
`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{"go.mod": "module a\n\ngo 1.26\n", "a_test.go": "package a\n\n" + tt.src})
			countIssues(t, newConfig(warn(modernRules...), false), Options{Write: true, Unsafe: true}, dir)

			got, _ := readText(t, filepath.Join(dir, "a_test.go"))
			if got != "package a\n\n"+tt.want {
				t.Errorf("got\n%s", got)
			}

			if err := compileError(got); err != nil {
				t.Errorf("%v\n%s", err, got)
			}
		})
	}
}

// A fix writes what the file calls a package, imports it when the file does not, and stays away when the code has
// something else with the name.
func TestModernFixes_Imports(t *testing.T) {
	t.Parallel()

	files := map[string]string{"go.mod": "module a\n\ngo 1.26\n"}
	fixable := map[string]bool{}

	for i, tt := range []struct {
		code     string
		packages []string // of the code and of its fix
		names    []string // that the fix needs from a dot import
	}{
		{`_ = fmt.Errorf("a")`, []string{"errors", "fmt"}, []string{"New"}},
		{`_ = errors.New(fmt.Sprintf("a%d", 1))`, []string{"errors", "fmt"}, []string{"Errorf"}},
		{`_ = fmt.Sprintf("a")`, []string{"fmt"}, nil},
		{`fmt.Printf("a")`, []string{"fmt"}, []string{"Print"}},
		{`println()`, []string{"fmt", "os"}, []string{"Fprintln", "Stderr"}},
		{`print("a")`, []string{"fmt", "os"}, []string{"Fprint", "Stderr"}},
		{`sort.Ints(x)`, []string{"slices", "sort"}, []string{"Sort"}},
		{`_ = append(append([]int(nil), x...), x...)`, []string{"slices"}, []string{"Concat"}},
		{`_ = func() error { if err := os.Chdir("a"); err != nil { return err }; return nil }`, []string{"fmt", "os"}, []string{"Errorf"}},
	} {
		hidden := append([]string{"_"}, tt.names...)
		for _, path := range tt.packages {
			hidden = append(hidden, path, "my"+path)
		}

		for j, file := range importForms(tt.code, tt.packages) {
			// The rules say nothing of a function that comes from a dot import.
			hasDot := slices.ContainsFunc(tt.packages, func(path string) bool {
				return strings.Contains(tt.code, path+".") && strings.Contains(file, "import . "+strconv.Quote(path))
			})

			for _, name := range hidden {
				path := fmt.Sprintf("p%d_%d_%s/a.go", i, j, name)
				files[path] = strings.Replace(file, "HIDDEN", name, 1)
				fixable[path] = name == "_" && !hasDot
			}
		}
	}

	for path, src := range files {
		if path != "go.mod" && compileError(src) != nil {
			delete(files, path) // it hides what the code uses, or two packages with a dot have the same name
		}
	}

	dir := writeFiles(t, files)
	cfg := newConfig(warn(append(slices.Clone(modernRules), "no-unwrapped-errors", "use-errorf")...), false)
	countIssues(t, cfg, Options{Write: true, Unsafe: true}, dir)

	fixed := 0

	for path, src := range files {
		got, _ := readText(t, filepath.Join(dir, filepath.FromSlash(path)))

		if got == src {
			if fixable[path] {
				t.Errorf("no fix of\n%s", src)
			}

			continue
		}

		fixed++

		if err := compileError(got); err != nil {
			t.Errorf("%v, after the fix of\n%s\n%s", err, src, got)
		}
	}

	if fixed < 400 {
		t.Errorf("only %d files with a fix", fixed)
	}
}

// importForms returns a file with a code in a function, once for each way to import the packages. Those that the code
// does not use are missing, blank, or in use somewhere else.
func importForms(code string, packages []string) []string {
	kept := map[string]string{"errors": "ErrUnsupported", "fmt": "Println", "os": "Args", "slices": "Max[[]int]", "sort": "Ints"}
	forms := []string{"package a\n\nIMPORT\nvar x []int\n\nKEEP\nfunc f(HIDDEN int) {\n\t" + code + "\n}\n"}

	for _, path := range packages {
		isUsed := strings.Contains(code, path+".")

		var next []string

		for _, form := range forms {
			with := func(name string) string {
				return strings.Replace(form, "IMPORT\n", "import "+name+strconv.Quote(path)+"\nIMPORT\n", 1)
			}

			for name, before := range map[string]string{"": path + ".", "my" + path + " ": "my" + path + ".", ". ": ""} {
				if isUsed {
					next = append(next, strings.ReplaceAll(with(name), path+".", before))
				} else {
					next = append(next, strings.Replace(with(name), "KEEP\n", "var _ = "+before+kept[path]+"\n\nKEEP\n", 1))
				}
			}

			if !isUsed {
				next = append(next, form, with("_ "))
			}
		}

		forms = next
	}

	for i, form := range forms {
		forms[i] = strings.NewReplacer("IMPORT\n", "", "KEEP\n", "").Replace(form)
	}

	return forms
}
