package naming

import (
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

		if !isNotation(id.Name) && isVariable(runner) && !isReassigned(runner, id) {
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

// isVariable reports whether the name being visited is of something that has a value in the body of a function,
// and not of a type.
func isVariable(runner *rules.Runner) bool {
	switch runner.Parent.(type) {
	case *ast.TypeSpec:
		return false
	case *ast.Field:
		if fn, ok := runner.Ancestor(paramType).(*ast.FuncType); ok && fn.TypeParams == runner.Ancestor(paramType-1) {
			return false
		}
	}

	return isInFunction(runner)
}

// unexported returns a name for the package only, or "" when the language takes it.
func (i *Initialisms) unexported(name string) string {
	name = i.goName(name)

	// The capital letters and numbers at the start are one word, but the S of HTTPServer starts the next one.
	last, end := 0, len(name)

	for at, r := range name {
		if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
			if !isDigit(name[last:]) && last > 0 && !isPlural(name[at:]) {
				at = last
			}

			end = at

			break
		}

		last = at
	}

	name = strings.ToLower(name[:end]) + name[end:]
	if token.IsKeyword(name) || predeclared(name) != notPredeclared {
		return ""
	}

	return name
}

// isPlural reports whether what comes after an initialism is only the s of URLs.
func isPlural(rest string) bool {
	after, ok := strings.CutPrefix(rest, "s")
	next, _ := utf8.DecodeRuneInString(after)

	return ok && !unicode.IsLower(next)
}
