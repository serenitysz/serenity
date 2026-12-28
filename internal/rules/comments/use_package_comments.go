package comments

import (
	"bytes"
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// UsePackageComments reports a package that no file says what it is for, and a comment about one that go
// doc leaves out or that does not start with its name.
func UsePackageComments(runner *rules.Runner, node ast.Node) {
	file := node.(*ast.File)
	if runner.IsTest() {
		return
	}

	const (
		missing = iota
		detached
		unusual
	)

	report := func(problem uint32, fix *rules.Edit) {
		runner.ReportFixable(file.Package, rules.Issue{ArgStr1: file.Name.Name, ArgInt1: problem}, fix)
	}

	// The word before a name in a comment about a package.
	prefix := "Package " + file.Name.Name

	if above := lastComment(file); above != file.Doc && startsWith(firstLine(above), prefix) {
		report(detached, attach(runner, above.End(), file.Package))
		return
	}

	switch line := firstLine(file.Doc); {
	case line == "":
		if isPlaceForDoc(runner, file) {
			report(missing, nil)
		}
	case file.Name.Name != "main" && !startsWith(line, prefix):
		report(unusual, nil)
	}
}

// lastComment returns the last comment before the package clause that says something, or nil.
func lastComment(file *ast.File) (last *ast.CommentGroup) {
	for _, group := range file.Comments {
		if group.Pos() > file.Package {
			break
		}

		if firstLine(group) != "" {
			last = group
		}
	}

	return last
}

// attach returns the edit that leaves nothing between a comment and the package clause.
func attach(runner *rules.Runner, from, to token.Pos) *rules.Edit {
	if len(bytes.TrimSpace(runner.Text(from, to))) > 0 {
		return nil
	}

	return runner.Replace(from, to, runner.LineBreak())
}

// isPlaceForDoc reports whether no file of the package has a comment about it, and file is the first one
// of the run where readers look.
func isPlaceForDoc(runner *rules.Runner, file *ast.File) bool {
	if runner.Headers == nil {
		return true
	}

	own, first := runner.TokenFile().Name(), true

	for other := range runner.Headers {
		switch {
		case other.Name.Name != file.Name.Name || strings.HasSuffix(other.Path, "_test.go"):
			continue
		case firstLine(other.Doc) != "", first && other.Checked && other.Path != own:
			return false
		}

		first = first && !other.Checked
	}

	return true
}
