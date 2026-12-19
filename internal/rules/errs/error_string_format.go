package errs

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type ErrorStringFormatRule struct {
	Severity rules.Severity
}

func (r *ErrorStringFormatRule) Name() string {
	return "error-string-format"
}

func (r *ErrorStringFormatRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ReturnStmt)(nil)}
}

func (r *ErrorStringFormatRule) Run(runner *rules.Runner, node ast.Node) {
	if runner.ShouldStop != nil && runner.ShouldStop() {
		return
	}

	if runner.ReachedMax() {
		return
	}

	ret := node.(*ast.ReturnStmt)

	for _, res := range ret.Results {
		call, ok := res.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 || !isErrorConstructor(call) {
			continue
		}

		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}

		msg, err := strconv.Unquote(lit.Value)
		if err != nil {
			continue
		}

		capitalized := startsCapitalized(runner.File, msg)
		punctuated := endsWithPunctuation(msg)

		if !capitalized && !punctuated {
			continue
		}

		var problems uint32
		if capitalized {
			problems |= rules.ErrorStringCapitalized
		}
		if punctuated {
			problems |= rules.ErrorStringPunctuated
		}

		issue := rules.Issue{
			ArgStr1:  rules.PackContext2(msg, rules.CurrentFunctionName(runner)),
			ArgInt1:  problems,
			ID:       rules.ErrorStringFormatID,
			Severity: r.Severity,
		}

		fixed, canFix := fixErrorLiteral(lit.Value, capitalized, punctuated)

		if canFix && runner.CanFix(rules.ErrorStringFormatID, lit.Pos()) {
			lit.Value = fixed
			runner.Modified = true
			runner.ReportFixed(lit.Pos(), issue)

			continue
		}

		if canFix {
			runner.ReportFixable(lit.Pos(), issue)
		} else {
			runner.Report(lit.Pos(), issue)
		}
	}
}

const errorPunctuation = ".!?:;"

func endsWithPunctuation(msg string) bool {
	return msg != "" && strings.IndexByte(errorPunctuation, msg[len(msg)-1]) >= 0
}

// startsCapitalized reports whether msg starts with a capital letter that is not part of an
// initialism or a name. Like staticcheck's ST1005, a first word with another capital letter
// or a digit after its first letter (HTTP, JSONError, GitHub, IPv6), with a dot, underscore
// or parenthesis (os.Open, Read()), or that names a package-level declaration of the file
// (a type or function) keeps its case.
func startsCapitalized(file *ast.File, msg string) bool {
	first, size := utf8.DecodeRuneInString(msg)
	if !unicode.IsUpper(first) {
		return false
	}

	word := msg
	if i := strings.IndexByte(msg, ' '); i >= 0 {
		word = msg[:i]
	}

	// The pronoun I, alone or in a contraction such as I'm, is always capitalized.
	if first == 'I' && (len(word) == size || word[size] == '\'' || strings.HasPrefix(word[size:], "’")) {
		return false
	}

	for _, r := range word[size:] {
		if unicode.IsUpper(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '(' {
			return false
		}
	}

	return !declaresTopLevel(file, strings.TrimRightFunc(word, unicode.IsPunct))
}

// declaresTopLevel reports whether the file declares name at package level.
func declaresTopLevel(file *ast.File, name string) bool {
	if file == nil || name == "" {
		return false
	}

	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name != nil && d.Name.Name == name {
				return true
			}
		case *ast.GenDecl:
			if d.Tok != token.IMPORT && genDeclDeclares(d, name) {
				return true
			}
		}
	}

	return false
}

// fixErrorLiteral rewrites the source text of a string literal: it drops trailing
// punctuation and lowercases the first letter. It edits the literal as written, so escape
// sequences and the quote style survive. No escape sequence ends in punctuation, so a
// trailing punctuation byte in the source is always a literal character. It reports false
// when the fix would leave an empty message or the first letter is written as an escape.
func fixErrorLiteral(raw string, lower, trim bool) (string, bool) {
	if len(raw) < 2 {
		return raw, false
	}

	quote := raw[:1]
	body := raw[1 : len(raw)-1]

	if trim {
		body = strings.TrimRight(body, errorPunctuation)
	}

	if lower {
		if body == "" || body[0] == '\\' {
			return raw, false
		}

		r, size := utf8.DecodeRuneInString(body)
		body = string(unicode.ToLower(r)) + body[size:]
	}

	if body == "" {
		return raw, false
	}

	return quote + body + quote, true
}
