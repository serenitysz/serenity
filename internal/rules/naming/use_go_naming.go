package naming

import (
	"bytes"
	"go/ast"
	"go/token"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseGoNaming returns the check for names with an underscore between their words, or in upper case, that
// match none of the patterns in allow. initialisms are for the name to use instead.
func UseGoNaming(allow []string, initialisms Initialisms) rules.Check {
	allowed := rules.CompilePatterns(allow)

	return func(runner *rules.Runner, node ast.Node) {
		name := node.(*ast.Ident).Name
		if strings.LastIndexByte(name, '_') <= 0 || takesKeyword(name) || !isChosen(runner, name) {
			return
		}

		if initialisms.goName(name) != name && !allowed.Match(name) {
			runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name, initialisms.better(runner, name))})
		}
	}
}

// UseInitialisms returns the check for names such as userId.
func UseInitialisms(initialisms Initialisms) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		name := node.(*ast.Ident).Name
		if !initialisms.wrongIn(name) || strings.LastIndexByte(name, '_') > 0 || !isChosen(runner, name) {
			return
		}

		runner.Report(node.Pos(), rules.Issue{ArgStr1: rules.PackContext2(name, initialisms.better(runner, name))})
	}
}

// wrongIn reports whether a name has an initialism in another case than it should.
func (i *Initialisms) wrongIn(name string) bool {
	if isLowerCase(name) {
		return false // as id is
	}

	for start := 0; start < len(name); {
		end := nextWord(name, start)
		if word := name[start:end]; i.has(word) && i.inCase(word, start == 0) != word {
			return true
		}

		if start = end; start < len(name) && name[start] == '_' {
			start++
		}
	}

	return false
}

// isLowerCase reports whether a name only has small letters, as most names do.
func isLowerCase(name string) bool {
	for i := range len(name) {
		if name[i] < 'a' || name[i] > 'z' {
			return false
		}
	}

	return true
}

// takesKeyword reports whether a name is a word of the language that only its _ makes a name, as type_.
func takesKeyword(name string) bool {
	word, ok := strings.CutSuffix(name, "_")
	return ok && (token.IsKeyword(word) || predeclared(word) != notPredeclared)
}

// isChosen reports whether the author of the file chose the name being visited: a test has one that go
// test asks for, and something else can ask for a method.
func isChosen(runner *rules.Runner, name string) bool {
	if name == "LastInsertId" || name == "kWh" {
		return false // the first one is of database/sql
	}

	switch runner.Parent.(type) {
	case *ast.ImportSpec:
		return false
	case *ast.FuncDecl:
		// A function for C code has a name for C.
		return !isTestEntryPoint(runner, name) && !bytes.Contains(runner.Src, []byte("//export "+name+runner.LineBreak()))
	case *ast.Field:
		_, isMethod := runner.Ancestor(fieldOwner).(*ast.InterfaceType)
		return !isMethod
	}

	return true
}
