package errs

import (
	"go/ast"
	"go/token"
	"slices"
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
	if runner.Stopped() {
		return
	}

	for _, res := range node.(*ast.ReturnStmt).Results {
		if lit, msg, ok := errorMessageLiteral(res); ok {
			r.check(runner, lit, msg)
		}
	}
}

// errorMessageLiteral returns the string literal an error constructor in a return gets as its
// message, with its value.
func errorMessageLiteral(res ast.Expr) (*ast.BasicLit, string, bool) {
	call, ok := res.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 || !isErrorConstructor(call) {
		return nil, "", false
	}

	lit, ok := call.Args[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return nil, "", false
	}

	msg, err := strconv.Unquote(lit.Value)
	if err != nil {
		return nil, "", false
	}

	return lit, msg, true
}

func (r *ErrorStringFormatRule) check(runner *rules.Runner, lit *ast.BasicLit, msg string) {
	capitalized := startsCapitalized(runner, msg)
	punctuated := endsWithPunctuation(msg)

	if !capitalized && !punctuated {
		return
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

	switch {
	case canFix && runner.CanFix(rules.ErrorStringFormatID, lit.Pos()):
		lit.Value = fixed
		runner.Modified = true
		runner.ReportFixed(lit.Pos(), issue)
	case canFix:
		runner.ReportFixable(lit.Pos(), issue)
	default:
		runner.Report(lit.Pos(), issue)
	}
}

// errorPunctuation leaves out the question mark: did you mean --config? is a fine message.
const errorPunctuation = ".!:;"

func endsWithPunctuation(msg string) bool {
	if msg == "" || strings.IndexByte(errorPunctuation, msg[len(msg)-1]) < 0 {
		return false
	}

	// Three dots after some text say that it was cut.
	text, cut := strings.CutSuffix(msg, "...")

	return !cut || text == ""
}

// startsCapitalized reports whether msg starts with a capital letter that is not part of an
// initialism or a name. Like staticcheck's ST1005, a first word with another capital letter
// or a digit after its first letter (HTTP, JSONError, GitHub, IPv6), with a dot, underscore
// or parenthesis (os.Open, Read()), or that names a type, function or method of the package
// keeps its case. So does a name of several words, such as Version Negotiation.
func startsCapitalized(runner *rules.Runner, msg string) bool {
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

	if next, _ := utf8.DecodeRuneInString(strings.TrimPrefix(msg[len(word):], " ")); unicode.IsUpper(next) {
		return false
	}

	name := strings.TrimRightFunc(word, unicode.IsPunct)

	return !isProperName(name) && !declaredInPackage(runner, name)
}

// isProperName reports the names that error messages often start with and that are never written
// in lowercase. Others need a suppression, since nothing tells them from any capitalized word.
func isProperName(word string) bool {
	switch word {
	case "Android", "Apple", "Azure", "Bluetooth", "Docker", "Git", "Go", "Google", "Java", "Kubernetes",
		"Linux", "Microsoft", "Python", "Redis", "Rust", "Unicode", "Unix", "Windows":
		return true
	}

	return false
}

// declaredInPackage reports whether the package has a declaration, or a method, called name.
func declaredInPackage(runner *rules.Runner, name string) bool {
	return slices.ContainsFunc(runner.Package, func(file *ast.File) bool {
		return declaresTopLevel(file, name) || slices.ContainsFunc(file.Decls, func(decl ast.Decl) bool {
			fn, ok := decl.(*ast.FuncDecl)
			return ok && fn.Name.Name == name
		})
	})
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
	if len(raw) < len(`""`) { // shorter than its own quotes
		return raw, false
	}

	quote := raw[:1]
	body := raw[1 : len(raw)-1]

	if trim {
		body = strings.TrimRight(strings.TrimRight(body, errorPunctuation), " ")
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
