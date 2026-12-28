package style

import (
	"bytes"
	"go/ast"
	"go/build/constraint"
	"go/version"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

const (
	// buildMinor is the version of Go that brought //go:build, and no longer reads a "// +build" next to it.
	buildMinor = 17
	// strictMinor is the first version of Go that does not build a module for a newer one.
	strictMinor = 21
	// loopMinor is the version of Go that gives each iteration of a loop its own variables.
	loopMinor = 22
)

// NoRedundantBuildTags reports a line that says when to build a file, or a part of it, when go knows that from another
// line, from the name of the file or from go.mod.
func NoRedundantBuildTags(runner *rules.Runner, node ast.Node) {
	var line *ast.Comment
	var old []*ast.Comment

	for _, group := range node.(*ast.File).Comments {
		if group.Pos() > runner.File.Package {
			break
		}

		for _, comment := range group.List {
			switch {
			case line != nil && constraint.IsPlusBuild(comment.Text):
				old = append(old, comment)
			case !constraint.IsGoBuild(comment.Text):
			case line != nil:
				return // go does not build a file with two of them
			default:
				line = comment
			}
		}
	}

	if line == nil {
		return
	}

	if len(old) > 0 {
		// HasGo would also count the version in the line, which an older Go does not read.
		if runner.GoMinor != nil && runner.GoMinor() < buildMinor {
			return
		}

		fix := removeLine(runner, old[0])
		for _, comment := range old[1:] {
			fix = fix.Then(removeLine(runner, comment))
		}

		runner.ReportFixable(old[0].Pos(), rules.Issue{ArgStr1: rules.PackContext2("", "the //go:build line says")}, fix)
	}

	reduceBuildLine(runner, line, len(old) > 0)
}

// reduceBuildLine reports the line with //go:build when a part of it holds for sure. The fix has to wait until the old
// lines are gone, since gofmt writes the line again from them.
func reduceBuildLine(runner *rules.Runner, line *ast.Comment, hasOld bool) {
	system, arch := nameTags(runner.TokenFile().Name())
	if system == "" && arch == "" && !strings.Contains(line.Text, "go1.") {
		return
	}

	expr, err := constraint.Parse(line.Text)
	if err != nil {
		return
	}

	minor, inName, inModule := moduleMinor(runner), false, false

	left, holds := reduce(expr, func(tag string) bool {
		if tag == system || tag == arch {
			inName = true
			return true
		}

		of, ok := strings.CutPrefix(tag, "go1.")
		n, err := strconv.Atoi(of)
		isOld := ok && err == nil && n <= minor
		inModule = inModule || isOld

		return isOld
	})
	if left == expr || left == nil && !holds {
		return // go needs all of it, or never builds the file
	}

	from := "the file name says"
	switch {
	case inName && inModule:
		from = "the file name and go.mod say"
	case inModule:
		from = "go.mod says"
	}

	issue := rules.Issue{ArgStr1: rules.PackContext2("", from)}
	fix := removeLine(runner, line)

	if left != nil {
		text := "//go:build " + left.String()
		issue = rules.Issue{ArgStr1: rules.PackContext2(text, from), ArgInt1: 1}
		fix = &rules.Edit{Text: text, Start: runner.Offset(line.Pos()), End: runner.Offset(line.End())}
	}

	if hasOld {
		fix = nil
	}

	// The version in the line is also that of the language for this file.
	if own := runner.File.GoVersion; own != "" && version.Compare(own, "go1.22") < 0 && minor >= loopMinor {
		runner.ReportUnsafeFixable(line.Pos(), issue, fix)
	} else {
		runner.ReportFixable(line.Pos(), issue, fix)
	}
}

// moduleMinor returns the minor version of Go in go.mod, or 0 when an older one may build the code too.
func moduleMinor(runner *rules.Runner) int {
	if runner.GoMinor == nil {
		return 0
	}

	minor := runner.GoMinor()
	if minor < strictMinor || minor == rules.NewestGo {
		return 0
	}

	return minor
}

// reduce returns what is left of a constraint without the tags that are set for sure. Nothing is left when they decide
// whether it holds.
func reduce(expr constraint.Expr, isSet func(tag string) bool) (left constraint.Expr, holds bool) {
	var x, y constraint.Expr
	var isOr bool

	switch e := expr.(type) {
	case *constraint.TagExpr:
		if isSet(e.Tag) {
			return nil, true
		}

		return expr, false
	case *constraint.NotExpr:
		if x, holds := reduce(e.X, isSet); x == nil {
			return nil, !holds
		}

		return expr, false
	case *constraint.AndExpr:
		x, y = e.X, e.Y
	case *constraint.OrExpr:
		x, y, isOr = e.X, e.Y, true
	}

	leftX, holdsX := reduce(x, isSet)
	leftY, holdsY := reduce(y, isSet)

	switch {
	case leftX == nil && holdsX == isOr, leftY == nil && holdsY == isOr:
		return nil, isOr
	case leftX == nil:
		return leftY, holdsY
	case leftY == nil:
		return leftX, false
	case leftX == x && leftY == y:
		return expr, false
	case isOr:
		return &constraint.OrExpr{X: leftX, Y: leftY}, false
	}

	return &constraint.AndExpr{X: leftX, Y: leftY}, false
}

// removeLine returns the edit that removes a comment with its line, and the blank lines after it when there is one
// above.
func removeLine(runner *rules.Runner, comment *ast.Comment) *rules.Edit {
	start, end := runner.Offset(comment.Pos()), runner.Offset(comment.End())
	above, rest := runner.Src[:start], runner.Src[end:]
	rest = rest[bytes.IndexByte(rest, '\n')+1:]

	if start == 0 || bytes.HasSuffix(above, []byte("\n\n")) || bytes.HasSuffix(above, []byte("\n\r\n")) {
		rest = bytes.TrimLeft(rest, "\r\n")
	}

	return &rules.Edit{Start: start, End: uint32(len(runner.Src) - len(rest))}
}

// nameTags returns the system and the architecture that a file is for by its name, as in clock_linux_amd64_test.go.
func nameTags(path string) (system, arch string) {
	name, _, _ := strings.Cut(filepath.Base(path), ".")
	name = strings.TrimSuffix(name, "_test")

	i := strings.LastIndexByte(name, '_')
	if i < 0 {
		return "", ""
	}

	last := name[i+1:]
	if isSystem(last) {
		return last, ""
	}

	if !isArch(last) {
		return "", ""
	}

	if j := strings.LastIndexByte(name[:i], '_'); j >= 0 && isSystem(name[j+1:i]) {
		return name[j+1 : i], last
	}

	return "", last
}

// isSystem reports whether go reads a word in the name of a file as a system.
func isSystem(word string) bool {
	switch word {
	case "aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "js", "linux", "nacl",
		"netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "zos":
		return true
	}

	return false
}

// isArch reports whether go reads a word in the name of a file as an architecture.
func isArch(word string) bool {
	switch word {
	case "386", "amd64", "amd64p32", "arm", "arm64", "arm64be", "armbe", "loong64", "mips", "mips64", "mips64le",
		"mips64p32", "mips64p32le", "mipsle", "ppc", "ppc64", "ppc64le", "riscv", "riscv64", "s390", "s390x",
		"sparc", "sparc64", "wasm":
		return true
	}

	return false
}
