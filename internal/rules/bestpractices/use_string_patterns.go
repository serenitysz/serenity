package bestpractices

import (
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// What is wrong with a text, in the order of the options in the message.
const (
	notAsAgreed = iota // which the config describes
	noMatch
	unwantedMatch
)

// textRule says what a text that a function gets looks like.
type textRule struct {
	rules.TextArgument
	pattern, not *regexp.Regexp // nil when the config has none
	message      string
}

// UseStringPatterns returns the check for the texts that some functions get.
func UseStringPatterns(patterns []rules.TextPattern) rules.Check {
	byFunc := map[string][]textRule{}

	for _, p := range patterns {
		rule := textRule{message: strings.Join(strings.Fields(p.Message), " ")} // an issue has one line

		if p.Pattern != "" {
			rule.pattern = regexp.MustCompile(p.Pattern)
		}

		if p.Not != "" {
			rule.not = regexp.MustCompile(p.Not)
		}

		arguments, _ := rules.ParseTextArguments(p.In) // a config with another one is not accepted

		for _, rule.TextArgument = range arguments {
			byFunc[rule.Func] = append(byFunc[rule.Func], rule)
		}
	}

	return func(runner *rules.Runner, node ast.Node) {
		call := node.(*ast.CallExpr)
		of, name := called(call.Fun)

		for i := range byFunc[name] {
			if rule := &byFunc[name][i]; isOf(runner, of, rule.Of) {
				rule.check(runner, call)
			}
		}
	}
}

func (t *textRule) check(runner *rules.Runner, call *ast.CallExpr) {
	if t.Index >= len(call.Args) {
		return
	}

	arg := call.Args[t.Index]
	if t.Field != "" {
		arg = fieldOf(arg, t.Field)
	}

	text, ok := textOf(arg)
	if !ok {
		return
	}

	var (
		issue rules.Issue
		wrong string
	)

	switch {
	case t.pattern != nil && !t.pattern.MatchString(text):
		issue.ArgInt1, wrong = noMatch, t.pattern.String()
	case t.not != nil && t.not.MatchString(text):
		issue.ArgInt1, wrong = unwantedMatch, t.not.String()
	default:
		return
	}

	if t.message != "" {
		issue.ArgInt1, wrong = notAsAgreed, t.message
	}

	issue.ArgStr1 = rules.PackContext2(strings.TrimPrefix(t.Of+"."+t.Func, "."), wrong)
	runner.Report(arg.Pos(), issue)
}

// called returns the name of the function that a call names, and what is before the dot of it, or nil.
func called(fn ast.Expr) (of ast.Expr, name string) {
	switch f := fn.(type) {
	case *ast.ParenExpr:
		return called(f.X)
	case *ast.IndexExpr:
		return called(f.X)
	case *ast.IndexListExpr:
		return called(f.X)
	case *ast.Ident:
		return nil, f.Name
	case *ast.SelectorExpr:
		return f.X, f.Sel.Name
	}

	return nil, ""
}

// isOf reports whether what is before the dot of a call has a name: a variable, a field, or a package that the
// file can call something else.
func isOf(runner *rules.Runner, x ast.Expr, name string) bool {
	switch x := x.(type) {
	case nil:
		return name == ""
	case *ast.Ident:
		return x.Name == name || slices.ContainsFunc(runner.File.Imports, func(spec *ast.ImportSpec) bool {
			return spec.Name != nil && spec.Name.Name == x.Name && path.Base(rules.ImportPath(spec)) == name
		})
	case *ast.SelectorExpr:
		return x.Sel.Name == name
	}

	return false
}

// fieldOf returns the value of a field in the literal of a struct, or of a pointer to one, or nil.
func fieldOf(expr ast.Expr, name string) ast.Expr {
	if ptr, ok := expr.(*ast.UnaryExpr); ok {
		expr = ptr.X
	}

	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil
	}

	for _, elt := range lit.Elts {
		if pair, ok := elt.(*ast.KeyValueExpr); ok && rules.ExprName(pair.Key) == name {
			return pair.Value
		}
	}

	return nil
}

// textOf returns the text of a literal, or of several with a + between them.
func textOf(expr ast.Expr) (string, bool) {
	switch x := expr.(type) {
	case *ast.ParenExpr:
		return textOf(x.X)
	case *ast.BasicLit:
		text, err := strconv.Unquote(x.Value)
		return text, err == nil && x.Kind == token.STRING
	case *ast.BinaryExpr:
		left, ok := textOf(x.X)
		if !ok {
			return "", false
		}

		right, ok := textOf(x.Y)

		return left + right, ok && x.Op == token.ADD
	}

	return "", false
}
