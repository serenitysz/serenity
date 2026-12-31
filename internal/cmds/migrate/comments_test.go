package migrate

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/serenitysz/serenity/internal/config"
	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/linter"
	"github.com/serenitysz/serenity/internal/rules"
)

const (
	commentsYML = `version: "2"
linters:
  default: none
  enable: [funlen, lll, mnd, revive, gosec, staticcheck, depguard]
  settings:
    funlen: { lines: 5, statements: -1, ignore-comments: false }
    lll: { line-length: 100 }
    depguard: { rules: { main: { deny: [{ pkg: log }] } } }
    staticcheck: { checks: [ST1005, SA1019] }
    revive:
      rules:
        - { name: argument-limit, arguments: [3] }
        - { name: exported }
        - { name: bare-return }
`
	commentsTOML = `[rule.argument-limit]
arguments = [3]
[rule.exported]
[rule.bare-return]
[rule.line-length-limit]
arguments = [100]
[rule.add-constant]
`
)

// changed runs the command with --comments on a.go and returns what it says and what the file has then.
func changed(t *testing.T, content, src string) (*comments, string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("SERENITY_CONFIG_PATH", "")

	name := ".golangci.yml"
	if strings.HasPrefix(content, "[") {
		name = "revive.toml"
	}

	for path, text := range map[string]string{name: content, "a.go": src} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return change(t)
}

func change(t *testing.T) (*comments, string) {
	t.Helper()

	var out strings.Builder
	if err := Run(&out, nil, Options{Comments: true, Format: "json", Preset: "none"}); err != nil {
		t.Fatalf("%v (hint %q)", err, exception.Hint(err))
	}

	r := &struct{ Comments comments }{}
	if err := json.Unmarshal([]byte(out.String()), r); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile("a.go")
	if err != nil {
		t.Fatal(err)
	}

	return &r.Comments, string(data)
}

func TestComments(t *testing.T) {
	const (
		long = `"0123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890"`
		tag  = "`01234567890123456789012345678901234567890123456789012345678901234567890123456789  012345`"
	)

	for name, tt := range map[string]struct {
		config    string // with that of golangci-lint without one
		src, want string // want is "" when nothing changes
	}{
		"at the end of a line": {
			src:  "var a = f(7) //nolint:mnd // the port",
			want: "var a = f(7) //serenity:ignore no-magic-numbers: the port",
		},
		"without a reason": {
			src:  "var a = f(7) // nolint: mnd",
			want: "var a = f(7) //serenity:ignore no-magic-numbers: migrated from golangci-lint",
		},
		"by an old name": {
			src:  "var a = f(7) //nolint:GoMND",
			want: "var a = f(7) //serenity:ignore no-magic-numbers: migrated from golangci-lint",
		},
		"with what stays": {
			src: "var a = f(7) //nolint:gosec,mnd // the port",
			want: `//serenity:ignore no-magic-numbers: the port
var a = f(7) //nolint:gosec // the port`,
		},
		"with what stays on both sides": {
			src: "var a = f(7) // nolint:gosec, mnd, errcheck",
			want: `//serenity:ignore no-magic-numbers: migrated from golangci-lint
var a = f(7) // nolint:gosec, errcheck`,
		},
		"the exact rule of a linter with many": {
			src: "func a(b, c, d, e int) {} //nolint:gosec,revive // motive",
			want: `//serenity:ignore max-params: motive
func a(b, c, d, e int) {} //nolint:gosec // motive`,
		},
		"above a function": {
			src: `// a does.
//
//nolint:funlen,revive // long ago
func a(b, c, d, e int) {
	_ = b
	_ = c
	_ = d
	_ = e
	_ = e
	_ = e
}`,
			want: `// a does.
//
//serenity:ignore max-func-lines, max-params: long ago
func a(b, c, d, e int) {
	_ = b
	_ = c
	_ = d
	_ = e
	_ = e
	_ = e
}`,
		},
		"above a function, with what stays": {
			src: `// a does.
//
//nolint:revive,gosec // long ago
func a(b, c, d, e int) {}`,
			want: `// a does.
//
//serenity:ignore max-params: long ago
//nolint:gosec // long ago
func a(b, c, d, e int) {}`,
		},
		"for all linters": {
			src: "func a(b, c, d, e int) {} //nolint // motive",
			want: `//serenity:ignore max-params: motive
func a(b, c, d, e int) {} //nolint // motive`,
		},
		"for all linters by name": {
			src: `//nolint:all
func a(b, c, d, e int) {}`,
			want: `//serenity:ignore max-params: migrated from golangci-lint
//nolint:all
func a(b, c, d, e int) {}`,
		},
		"for the whole file": {
			src: `//nolint:mnd // a table
package a

var a = f(7)`,
			want: `//serenity:ignore-file no-magic-numbers: a table
package a

var a = f(7)`,
		},
		"two names for one rule": {
			config: `version: "2"
linters: { default: none, enable: [nakedret, revive], settings: { nakedret: { max-func-lines: 0 }, revive: { rules: [{ name: bare-return }] } } }
`,
			src: `func a() (b int) {
	return //nolint:nakedret,revive // short
}`,
			want: `func a() (b int) {
	return //serenity:ignore no-bare-returns: short
}`,
		},
		"of an import": {
			src:  "import _ \"log\" //nolint:depguard // legacy",
			want: "import _ \"log\" //serenity:ignore no-restricted-imports: legacy",
		},
		"a line that is too long without its comment": {
			src: `func b() {
	f(` + long + `) //nolint:lll,gosec // a hash
}`,
			want: `func b() {
	//serenity:ignore max-line-length: a hash
	f(` + long + `) //nolint:gosec // a hash
}`,
		},
		"a line that only its comment makes too long": {
			src: `func b() {
	f("012345678901234567890123456789012345678901234567890123456789", 1) //nolint:lll // some long reason
}`,
			want: `func b() {
	f("012345678901234567890123456789012345678901234567890123456789", 1)
}`,
		},
		"a line that would become too long": {
			src: `func b() {
	f("0123456789012345678901234567890123456789012345678901234567890123", 7) //nolint:mnd // why
}`,
			want: `func b() {
	//serenity:ignore no-magic-numbers: why
	f("0123456789012345678901234567890123456789012345678901234567890123", 7)
}`,
		},
		"a long line that starts a block": {
			src: `func b() {
	if f(` + long + `) { //nolint:lll // a hash
		f(` + long + `)
	}
}`,
			want: `func b() {
	if f(` + long + `) { //serenity:ignore max-line-length: a hash
		f(` + long + `)
	}
}`,
		},
		"a block with an issue that it does not hide": {
			src: `func b() {
	if f(7) { //nolint:mnd,gosec // why
		f(8)
	}
}`,
			want: `func b() {
	if f(7) { //nolint:gosec // why //serenity:ignore no-magic-numbers: why
		f(8)
	}
}`,
		},
		"a line that starts in a string": {
			src:  "var b = f(`x\ny`, 7) //nolint:mnd,gosec // why",
			want: "var b = f(`x\ny`, 7) //nolint:gosec // why //serenity:ignore no-magic-numbers: why",
		},
		"a long line of the documentation": {
			src: `// b has ` + long + `
//
//nolint:lll // a link
func b() {}`,
			want: `// b has ` + long + `
//
//serenity:ignore max-line-length: a link
func b() {}`,
		},
		"a reason that does not fit in the line": {
			src: `//nolint:revive // this one has a reason of so many words that they do not fit after the name of it
func a(b, c, d, e int) {}`,
			want: `//serenity:ignore max-params: this one has a reason of so many words that they do not fit after the name of it
func a(b, c, d, e int) {}`,
		},
		"only the first of a group is for what is below": {
			src: `//nolint:gosec
//nolint:revive
func a(b, c, d, e int) {}`,
		},
		"nothing that Serenity finds": {
			src: "var a = f(1) //nolint:mnd,revive // the port",
		},
		"not what it says": {
			src: "var a = f(7) //nolint:mnd the port",
		},
		"prose": {
			src: "var a = f(7) // nolintlint:mnd is another one",
		},
		"another column": {
			src: `func b() {
//nolint:mnd
	f(7)
}`,
		},
		"one that is already here": {
			src: "var a = f(7) //nolint:gosec // x //serenity:ignore no-magic-numbers: y",
		},
		"Revive in golangci-lint": {
			src: `//revive:disable-next-line:argument-limit // motive
func a(b, c, d, e int) {}`,
			want: `//serenity:ignore max-params: motive
func a(b, c, d, e int) {}`,
		},
		"Revive for a line": {
			config: commentsTOML,
			src:    "func a(b, c, d, e int) {} //revive:disable-line:argument-limit,exported motive",
			want: `//serenity:ignore max-params: motive
func a(b, c, d, e int) {} //revive:disable-line:exported motive`,
		},
		"Revive for a line, all rules": {
			config: commentsTOML,
			src:    "func a(b, c, d, e int) {} //revive:disable-line",
			want: `//serenity:ignore max-params: migrated from revive
func a(b, c, d, e int) {} //revive:disable-line`,
		},
		"Revive for the next line, below which are others": {
			config: commentsTOML,
			src: `func a() {
	//revive:disable-next-line:add-constant
	if f(7) {
		f(8)
	}
}`,
		},
		"Revive for a range": {
			config: commentsTOML,
			src: `//revive:disable:argument-limit,exported motive

func a(b, c, d, e int) {}

//revive:enable:argument-limit

func b(b, c, d int) {}

//revive:enable:exported`,
			want: `//serenity:ignore-start max-params: motive
//revive:disable:exported motive

func a(b, c, d, e int) {}

//serenity:ignore-end max-params

func b(b, c, d int) {}

//revive:enable:exported`,
		},
		"Revive for a range, all rules": {
			config: commentsTOML,
			src: `//revive:disable

func a(b, c, d, e int) {}

//revive:enable`,
			want: `//serenity:ignore-start max-params: migrated from revive
//revive:disable

func a(b, c, d, e int) {}

//serenity:ignore-end max-params
//revive:enable`,
		},
		"Revive for a range, in one group with a line that it shows": { // it starts at the last one
			config: commentsTOML,
			src: `//revive:disable:line-length-limit
// ` + strings.Repeat("a ", 60) + `
//
func a(b string) { a(` + long + `) }

//revive:enable`,
		},
		"Revive for two ranges with one end": {
			config: commentsTOML,
			src: `//revive:disable:argument-limit
//revive:disable:add-constant

func a(b, c, d, e int) { f(7) }

//revive:enable`,
			want: `//serenity:ignore-start max-params: migrated from revive
//serenity:ignore-start no-magic-numbers: migrated from revive

func a(b, c, d, e int) { f(7) }

//serenity:ignore-end max-params, no-magic-numbers`,
		},
		"Revive for the rest of the file": {
			config: commentsTOML,
			src: `// Copyright

// Package a is one.
package a

import "fmt"

//revive:disable:argument-limit motive

func a(b, c, d, e int) { fmt.Print() }`,
			want: `// Copyright

//serenity:ignore-file max-params: motive

// Package a is one.
package a

import "fmt"

func a(b, c, d, e int) { fmt.Print() }`,
		},
		"Revive for the whole file": {
			config: commentsTOML,
			src: `//revive:disable:argument-limit motive

package a

func a(b, c, d, e int) {}`,
			want: `//serenity:ignore-file max-params: motive

package a

func a(b, c, d, e int) {}`,
		},
		"Revive for the rest of a file with others before": {
			config: commentsTOML,
			src: `func b(b, c, d, e int) {}

//revive:disable:argument-limit motive

func a(b, c, d, e int) {}`,
		},
		"lined up with another": { // golangci-lint takes the first one for the line of the second one too
			src: `type a struct {
	bcd string ` + long + ` //nolint:lll
	e   string ` + long + ` //nolint:lll // motive
}`,
			want: `type a struct {
	//serenity:ignore max-line-length: migrated from golangci-lint
	bcd string ` + long + `
	//serenity:ignore max-line-length: motive
	e string ` + long + `
}`,
		},
		"a line that is too long only next to others": {
			src: `type a struct {
	bcdefgh string
	i       string ` + tag + ` //nolint:lll
}`,
			want: `type a struct {
	bcdefgh string
	i       string ` + tag + ` //serenity:ignore max-line-length: migrated from golangci-lint
}`,
		},
		"for the line below by chance": { // where a 7 starts in the same column
			src: `var a = f(7) //nolint:mnd
var bb = g(f(7))`,
		},
		"above a line that is shorter": { // so its column is not in that line
			src: `var a = f(7) //nolint:mnd
var (
	bcd = f(7)
)`,
			want: `var a = f(7) //serenity:ignore no-magic-numbers: migrated from golangci-lint
var (
	bcd = f(7)
)`,
		},
		"a line that is full, above a block with more": {
			src: `func a(b, c, d int) {
	if b == 1111111111 && c == 11111111111 { //nolint:mnd,gosec // motive
		f(7)
	}
}`,
		},
		"a function with documentation, where something stays": {
			src: `// a does.
func a(b, c, d, e int) { //nolint:gosec,revive // motive
	b = c
}`,
			want: `// a does.
//
//serenity:ignore max-params: motive
func a(b, c, d, e int) { //nolint:gosec // motive
	b = c
}`,
		},
		"next to a comment with the same issue": { // which ours above the line would hide too
			src: `func a() {
	// ` + strings.Repeat("with many words ", 8) + `
	b(` + long + `) //nolint:gosec,lll
}`,
			want: `func a() {
	// ` + strings.Repeat("with many words ", 8) + `
	b(` + long + `) //nolint:gosec //serenity:ignore max-line-length: migrated from golangci-lint
}`,
		},
		"a linter without the rule": {
			src: "var a = f(7) //nolint:revive",
		},
		"a long reason where only the end of the line is left": {
			src: `var a = f(` + "`" + `
` + "`" + `, 7) //nolint:mnd // this one has a reason of so many words that they do not fit after the name of it at all`,
			want: `var a = f(` + "`" + `
` + "`" + `, 7) //serenity:ignore no-magic-numbers: this one has a reason of so many words that they do not fit after the name of it at all`,
		},
		"golangci-lint next to Revive alone": {
			config: commentsTOML,
			src:    "func a(b, c, d, e int) {} //nolint:revive",
		},
	} {
		t.Run(name, func(t *testing.T) {
			src, want := inPackage(tt.src), inPackage(tt.want)
			if tt.want == "" {
				want = src
			}

			content := tt.config
			if content == "" {
				content = commentsYML
			}

			_, got := changed(t, content, src)
			if got != want {
				t.Fatalf("got\n%s\nwant\n%s", got, want)
			}

			holds(t, src, got)
		})
	}
}

// Only the comments of a file change, and only in the files that serenity check looks into.
func TestCommentsOfOddFiles(t *testing.T) {
	const ours = "//serenity:ignore no-magic-numbers: motive"

	for name, tt := range map[string]struct{ src, want string }{
		"CRLF": {
			"package a\r\n\r\nvar a = f(7) //nolint:gosec,mnd // motive\r\n\r\n//nolint:mnd // motive\r\nvar b = f(7)\r\n",
			"package a\r\n\r\n" + ours + "\r\nvar a = f(7) //nolint:gosec // motive\r\n\r\n" + ours + "\r\nvar b = f(7)\r\n",
		},
		"CRLF, for the rest of the file": {
			"package a\r\n\r\nfunc a() {\r\n\t//revive:disable:argument-limit motive\r\n\r\n\tf(1)\r\n}\r\n\r\nfunc b(c, d, e, f int) {}\r\n",
			"//serenity:ignore-file max-params: motive\r\n\r\npackage a\r\n\r\nfunc a() {\r\n\r\n\tf(1)\r\n}\r\n\r\nfunc b(c, d, e, f int) {}\r\n",
		},
		"BOM": {
			"\ufeffpackage a\n\nvar a = f(7) //nolint:mnd // motive\n", "\ufeffpackage a\n\nvar a = f(7) " + ours + "\n",
		},
		"no line break at the end": {
			"package a\n\nvar a = f(7) //nolint:mnd // motive", "package a\n\nvar a = f(7) " + ours,
		},
		"not formatted": {
			"package a\n\nvar a=f(7) //nolint:mnd // motive\nvar  b  int\n", "package a\n\nvar a=f(7) " + ours + "\nvar  b  int\n",
		},
		"generated":   {"// Code generated by x. DO NOT EDIT.\n\npackage a\n\nvar a = f(7) //nolint:mnd\n", ""},
		"not valid":   {"package a\n\nvar a = f(7 //nolint:mnd\n", ""},
		"not even Go": {"//nolint:mnd\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			if _, got := changed(t, commentsYML, tt.src); got != cmp.Or(tt.want, tt.src) {
				t.Errorf("got %q", got)
			}
		})
	}
}

// The places of the comments that stay are those that they have once the others changed.
func TestCommentsThatStayMove(t *testing.T) {
	const src = "package a\n\n//nolint:mnd // motive\n\nvar a = f(7) //nolint:gosec,mnd\n\n" +
		"// b does.\nfunc b(c, d, e, f int) {} //nolint:gosec,revive\n\n//nolint:mnd\nvar c = 1\n"

	found, got := changed(t, commentsYML, src)

	for _, left := range found.Left {
		if lines := strings.Split(got, "\n"); left.Line > len(lines) || lines[left.Line-1] != left.Text {
			t.Errorf("line %d is not %q:\n%s", left.Line, left.Text, got)
		}
	}

	if len(found.Left) != 2 || found.Total != 2 {
		t.Errorf("got %+v", found)
	}
}

// A file that cannot change is an error, and the next run goes on from there.
func TestCommentsOfAFileThatStays(t *testing.T) {
	if os.Getuid() <= 0 { // root can write any file, and Windows has no such modes
		t.Skip("any file can be written")
	}

	t.Chdir(t.TempDir())

	const src = "package a\n\nvar a = f(7) //nolint:mnd\n"
	for path, text := range map[string]string{".golangci.yml": commentsYML, "a.go": src, "b.go": src} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Chmod("b.go", 0o444); err != nil {
		t.Fatal(err)
	}

	opts := Options{Comments: true, Format: "json", Preset: "none"}
	if err := Run(io.Discard, nil, opts); err == nil || !strings.Contains(err.Error(), "b.go") {
		t.Errorf("got the error %v", err)
	}

	if err := os.Chmod("b.go", 0o644); err != nil {
		t.Fatal(err)
	}

	if found, _ := change(t); found.Total != 1 {
		t.Errorf("the second run changes %d comments", found.Total)
	}
}

// The report says what comes of the comments, before and after they change, and how to change them.
func TestReportOfComments(t *testing.T) {
	const (
		left = `warn  left alone, as ours would not hide the same:
  b.go:3

info  left alone, as Serenity finds nothing there:
  c.go:3

`
		created = `done  created serenity.json from .golangci.yml, with 2 rules
`
		table = `
  mnd                    no-magic-numbers • not in *_test.go
  revive argument-limit  max-params • max 3

warn  1 difference
  mnd  it only looks at numbers in some places, and this
       rule anywhere

info  nothing else is on in .golangci.yml, so it can go

`
	)

	files := map[string]string{
		".golangci.yml": `version: "2"
linters:
  default: none
  enable: [mnd, revive]
  settings: { revive: { rules: [{ name: argument-limit, arguments: [3] }] } }
`,
		"a.go":      "package a\n\nfunc a(b, c, d, e int) {} //nolint:revive\n",
		"a_test.go": "package a\n",
		"b.go":      "package a\n\nvar a = f(7) //nolint:mnd\nvar bb = g(f(7))\n", // the last 7 is in the same column
		"c.go":      "package a\n\nvar c = 1 //nolint:mnd\n",
	}

	for name, runs := range map[string][]struct {
		opts Options
		want string
	}{
		"later": {
			{Options{}, created + table + `  check    serenity check ./...
  comments serenity migrate --comments • 1 comment
`},
			{Options{Comments: true, DryRun: true, Again: "serenity migrate --dry-run --comments"}, `info  would change 1 comment in 1 file

` + left + `  change   serenity migrate --comments
`},
			{Options{Comments: true}, `done  changed 1 comment in 1 file

` + left + `  check    serenity check ./...
`},
			{Options{Comments: true}, `info  no comments to change

` + left + `  check    serenity check ./...
`},
		},
		"at once": {
			{Options{Comments: true, DryRun: true, Again: "serenity migrate --comments --dry-run"}, `info  would create serenity.json from .golangci.yml, with 2 rules
info  would change 1 comment in 1 file
` + table + left + `  create   serenity migrate --comments
`},
			{Options{DryRun: true, Again: "serenity migrate --dry-run"}, `info  would create serenity.json from .golangci.yml, with 2 rules
` + table + `  create   serenity migrate
  comments serenity migrate --comments • 1 comment
`},
			{Options{Comments: true}, created + `done  changed 1 comment in 1 file
` + table + left + `  check    serenity check ./...
`},
		},
		"by name": {
			{Options{Linter: "golangci", Path: ".golangci.yml", Output: "lint.json"}, `done  created lint.json from .golangci.yml, with 2 rules
` + table + `  check    serenity check -c lint.json ./...
  comments serenity migrate golangci --path .golangci.yml -o lint.json --comments • 1 comment
`},
			{Options{Linter: "golangci", Path: ".golangci.yml", Output: "lint.json", Comments: true}, `done  changed 1 comment in 1 file

` + left + `  check    serenity check -c lint.json ./...
`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("SERENITY_CONFIG_PATH", "")

			for path, text := range files {
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			for _, run := range runs {
				run.opts.Preset, run.opts.Format = "none", "pretty"

				var out strings.Builder
				if err := Run(&out, nil, run.opts); err != nil {
					t.Fatal(err)
				}

				if out.String() != run.want {
					t.Errorf("got\n%s\nwant\n%s", out.String(), run.want)
				}
			}
		})
	}
}

// The comments can wait: they change with the config that is there by then, wherever it is, and also when
// the other linter has given up its rules, or its config is gone.
func TestCommentsLater(t *testing.T) {
	const (
		ours   = `{ "linter": { "preset": "none", "rules": { "no-magic-numbers": "error", "max-params": { "max": 3 } } } }`
		theirs = "version: \"2\"\nlinters: { default: none, enable: [errcheck], disable: [mnd] }\n"
		src    = "package a\n\nvar a = f(7) //nolint:mnd // motive\n\nfunc b(c, d, e, f int) {} //nolint:gocritic,revive // motive\n"
		want   = "package a\n\nvar a = f(7) //serenity:ignore no-magic-numbers: motive\n\n" +
			"//serenity:ignore max-params: motive\nfunc b(c, d, e, f int) {} //nolint:gocritic // motive\n"
	)

	for name, tt := range map[string]struct {
		files map[string]string
		in    string
		opts  Options
	}{
		"the other config is gone":   {map[string]string{"serenity.json": ours}, ".", Options{}},
		"its rules are off":          {map[string]string{"serenity.json": ours, ".golangci.yml": theirs}, ".", Options{}},
		"JSONC":                      {map[string]string{"serenity.jsonc": "// ours\n" + ours, ".golangci.yml": theirs}, ".", Options{}},
		"from a folder below":        {map[string]string{"serenity.json": ours, ".golangci.yml": theirs}, "b/c", Options{}},
		"from below, and it is gone": {map[string]string{"serenity.json": ours}, "b/c", Options{}},
		"another name":               {map[string]string{"lint.json": ours, ".golangci.yml": theirs}, ".", Options{Output: "lint.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("SERENITY_CONFIG_PATH", "")

			tt.files["go.mod"] = "module a\n"
			tt.files[tt.in+"/a.go"] = src

			for path, text := range tt.files {
				path = filepath.Join(dir, path)
				if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
					t.Fatal(err)
				}
			}

			t.Chdir(filepath.Join(dir, tt.in))

			tt.opts.Comments, tt.opts.Preset, tt.opts.Format = true, "none", "pretty"

			var out strings.Builder
			if err := Run(&out, nil, tt.opts); err != nil {
				t.Fatal(err)
			}

			if got, err := os.ReadFile("a.go"); err != nil || string(got) != want {
				t.Errorf("got\n%s\n%v\n%s", got, err, out.String())
			}

			for path, text := range tt.files {
				if got, _ := os.ReadFile(filepath.Join(dir, path)); !strings.HasSuffix(path, "a.go") && string(got) != text {
					t.Errorf("%s changed:\n%s", path, got)
				}
			}
		})
	}
}

// inPackage returns the text of a file with some declarations.
func inPackage(src string) string {
	if !strings.Contains(src, "package a\n") {
		src = "package a\n\n" + src
	}

	return src + "\n"
}

// holds checks what goes for any file that was changed: it has the same code, no more for go doc to show, it is
// formatted if it was, all of its suppressions are right and needed, and there is nothing more to change.
func holds(t *testing.T, before, after string) {
	t.Helper()

	if code(before) != code(after) {
		t.Errorf("the code changed:\n%s", after)
	}

	was := textOfComments(before)
	for _, line := range textOfComments(after) {
		if !slices.Contains(was, line) && !strings.HasPrefix(line, "nolint:") { // what stays of one is as it was written
			t.Errorf("go doc can show %q now:\n%s", line, after)
		}
	}

	if isFormatted(before) && !isFormatted(after) {
		t.Errorf("it is not formatted:\n%s", after)
	}

	for _, issue := range check(t) {
		if rule, _ := rules.GetMetadata(issue.ID); rule.Group == rules.AlwaysOn {
			t.Errorf("line %d: %s", issue.LineNumber(), rules.FormatMessage(issue))
		}
	}

	if found, again := change(t); found.Total != 0 || again != after {
		t.Errorf("a second run changes %d comments:\n%s", found.Total, again)
	}
}

// code returns the tokens of a file but its comments.
func code(src string) string {
	var (
		s   scanner.Scanner
		b   strings.Builder
		set = token.NewFileSet()
	)

	s.Init(set.AddFile("a.go", -1, len(src)), []byte(src), nil, 0)

	for {
		_, tok, text := s.Scan()
		if tok == token.EOF {
			return b.String()
		}

		fmt.Fprintln(&b, tok, text)
	}
}

// textOfComments returns the lines of the comments of a file that are for people: Go takes the others for directives.
func textOfComments(src string) (lines []string) {
	file, _ := parser.ParseFile(token.NewFileSet(), "a.go", src, parser.ParseComments)

	for _, group := range file.Comments {
		lines = append(lines, strings.Split(group.Text(), "\n")...)
	}

	return lines
}

func isFormatted(src string) bool {
	text, err := format.Source([]byte(src))
	return err == nil && string(text) == src
}

// check returns the issues that the config here finds in this folder.
func check(t *testing.T) (all []rules.Issue) {
	t.Helper()

	cfg, err := config.Read("serenity.json")
	if err != nil {
		t.Fatal(err)
	}

	cfg.Cache.Off = true
	dir, _ := os.Getwd()

	err = linter.New(cfg, linter.Options{}).Run([]string{dir}, func() linter.Renderer {
		return func(issues []rules.Issue, _ linter.Sources) func() error {
			mine := slices.Clone(issues)
			return func() error { all = append(all, mine...); return nil }
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	return all
}
