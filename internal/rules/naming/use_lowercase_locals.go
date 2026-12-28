package naming

import (
	"cmp"
	"go/ast"
	"go/token"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseLowercaseLocals returns the check for parameters, results and variables of a function whose name starts
// with a capital letter, as only what other packages can use does. initialisms are for the name to use instead.
// Names with an underscore are left to UseGoNaming, which people tell what they allow.
func UseLowercaseLocals(initialisms Initialisms) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		id := node.(*ast.Ident)
		if !id.IsExported() || runner.CurrentFunc.Name == "" || strings.Contains(id.Name, "_") {
			return
		}

		if !isNotation(id.Name) && isLocal(runner) && isInFunction(runner) {
			runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, initialisms.unexported(id.Name))})
		}
	}
}

// isNotation reports whether the capital letters of a name are those of another field, where X and x are two
// things: the X1 of mathematics, the Rn of a processor and the units KB and KiB, but not the word ID.
func isNotation(name string) bool {
	const longest = 2

	letters := 0

	for _, r := range strings.TrimSuffix(name, "iB") {
		if !unicode.IsDigit(r) {
			letters++
		}
	}

	return letters <= longest && !IsInitialism(name)
}

// isLocal reports whether the name being visited is that of a variable or a constant in a function, or of a
// parameter, a result or a receiver, and not of a type, a field or a method.
func isLocal(runner *rules.Runner) bool {
	switch runner.Parent.(type) {
	case *ast.FuncDecl, *ast.TypeSpec:
		return false
	case *ast.Field:
		switch owner := runner.Ancestor(fieldOwner).(type) {
		case *ast.FuncDecl:
			return true // a receiver
		case *ast.FuncType:
			return owner.TypeParams != runner.Ancestor(fieldOwner-1)
		}

		return false
	}

	return runner.CurrentFunc.Name != ""
}

// better returns the name to use instead of the one being visited. What only a function sees gets a small letter
// first, since UseLowercaseLocals asks for that.
func (i *Initialisms) better(runner *rules.Runner, name string) string {
	should := i.goName(name)
	if !ast.IsExported(should) || isNotation(should) || !isLocal(runner) {
		return should
	}

	return cmp.Or(i.unexported(name), should)
}

// unexported returns a name for the package only, or "" when the language takes it.
func (i *Initialisms) unexported(name string) string {
	name = i.camelCase(name, true)
	if token.IsKeyword(name) || predeclared(name) != notPredeclared {
		return ""
	}

	return name
}

// firstWord returns the end of the first word of a name that nextWord takes for one: the capital letters and the
// numbers at its start are a word, but the S of HTTPServer starts the next one.
func firstWord(name string) int {
	last := 0

	for at, r := range name {
		if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
			if last > 0 && !isDigit(name[last:]) && !isPlural(name[at:]) {
				return last
			}

			break
		}

		last = at
	}

	return len(name)
}

// isPlural reports whether what comes after an initialism is only the s of URLs.
func isPlural(rest string) bool {
	after, ok := strings.CutPrefix(rest, "s")
	next, _ := utf8.DecodeRuneInString(after)

	return ok && !unicode.IsLower(next)
}
