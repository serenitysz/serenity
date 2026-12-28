package bestpractices

import (
	"cmp"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// shortest is how many characters a string has at least when a name says more than the string itself.
const shortest = 3

// CollectStrings keeps a string of a function for the end of the file. A struct tag has no use for a name, and a
// constant and the key of a literal have one.
func CollectStrings(runner *rules.Runner, node ast.Node) {
	lit := node.(*ast.BasicLit)
	if lit.Kind != token.STRING || len(lit.Value) < shortest+len(`""`) || runner.ConstDepth > 0 || runner.IsTest() {
		return
	}

	if _, ok := runner.Stack[1].(*ast.FuncDecl); !ok {
		return
	}

	switch parent := runner.Parent.(type) {
	case *ast.Field:
		return
	case *ast.KeyValueExpr:
		if parent.Key == lit {
			return
		}
	}

	runner.Texts = append(runner.Texts, rules.Text{Lit: lit, Call: callOf(runner.Stack)})
}

// callOf returns the closest call that the last node of a stack is an argument of, or nil. The code of a function
// literal is not an argument, even when the literal is.
func callOf(stack []ast.Node) *ast.CallExpr {
	for _, node := range slices.Backward(stack) {
		switch n := node.(type) {
		case *ast.CallExpr:
			return n
		case *ast.FuncLit, ast.Stmt:
			return nil
		}
	}

	return nil
}

// logs matches the functions that get text for people, which no code compares: panic, those that are called as a
// level, such as Info or http.Error, and those of a logger, whose name ends in logger or log, but is not a word such
// as blog, catalog, backlog or prolog.
const logs = `^panic$|^zap\.|\.(Debug|Info|Warn|Error)(w|ln|Context)?$|` +
	`(Log|(?i:logger|logrus|(^|[._])([ac-z]|\w*[^\Wabko])?log))(\.|$)`

// NoRepeatedStrings returns the check for strings that a file has more than limit times. Those in allow can be
// there more often, and those in the arguments of logs and of the functions in allowIn do not count.
func NoRepeatedStrings(limit int, allow []any, allowIn []string) rules.Check {
	skipped := rules.CompilePatterns(append([]string{logs}, allowIn...))

	return func(runner *rules.Runner, _ ast.Node) {
		texts := runner.Texts
		slices.SortFunc(texts, func(a, b rules.Text) int {
			return cmp.Or(strings.Compare(a.Lit.Value, b.Lit.Value), cmp.Compare(a.Lit.ValuePos, b.Lit.ValuePos))
		})

		for start, end := 0, 0; start < len(texts); start = end {
			for end < len(texts) && texts[end].Lit.Value == texts[start].Lit.Value {
				end++
			}

			if end-start <= limit {
				continue
			}

			if same := countable(texts[start:end], allow, skipped); len(same) > limit {
				runner.Report(same[0].Lit.Pos(), rules.Issue{
					ArgStr1: shorten(same[0]), ArgInt1: uint32(limit), ArgInt2: uint32(len(same)),
				})
			}
		}

		clear(texts) // it holds the tree
		runner.Texts = texts[:0]
	}
}

// countable returns those of texts, which are all the same, that count.
func countable(texts []rules.Text, allow []any, skipped rules.Patterns) []rules.Text {
	if text := valueOf(texts[0]); !canHaveName(text) || slices.Contains(allow, any(text)) {
		return nil
	}

	return slices.DeleteFunc(texts, func(t rules.Text) bool { return isOneOf(skipped, t.Call) })
}

func valueOf(text rules.Text) string {
	value, _ := strconv.Unquote(text.Lit.Value)
	return value
}

// isOneOf reports whether a call is of one of the functions, or of a method of what one returns, such as the last
// one of log.Info().Str("name", name). Nil is no call.
func isOneOf(functions rules.Patterns, call *ast.CallExpr) bool {
	for call != nil {
		if functions.Match(rules.CalleeName(call.Fun)) {
			return true
		}

		method, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}

		call, _ = method.X.(*ast.CallExpr)
	}

	return false
}

// canHaveName reports whether a name can say more than a text. None can for a separator, and a format has to be
// next to its arguments.
func canHaveName(text string) bool {
	return utf8.RuneCountInString(text) >= shortest && !strings.Contains(text, "%") &&
		strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// shorten returns the value of a text, or the start of a long one.
func shorten(text rules.Text) string {
	const longest = 40

	value := valueOf(text)
	if len(value) <= longest {
		return value
	}

	return strings.ToValidUTF8(value[:longest], "") + "..."
}
