package errs

import (
	"bytes"
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

type UseErrorStringFormatRule struct {
	Severity rules.Severity
}

func (r *UseErrorStringFormatRule) Name() string {
	return "use-error-string-format"
}

func (r *UseErrorStringFormatRule) Targets() []ast.Node {
	return []ast.Node{(*ast.ReturnStmt)(nil)}
}

func (r *UseErrorStringFormatRule) Run(runner *rules.Runner, node ast.Node) {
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

func (r *UseErrorStringFormatRule) check(runner *rules.Runner, lit *ast.BasicLit, msg string) {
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
		ID:       rules.UseErrorStringFormatID,
		Severity: r.Severity,
	}

	runner.ReportFixable(lit.Pos(), issue, fixErrorLiteral(runner, lit, capitalized, punctuated))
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
	for file := range runner.FilesDeclaring(name) {
		if declaresTopLevel(file, name) || slices.ContainsFunc(file.Decls, func(decl ast.Decl) bool {
			fn, ok := decl.(*ast.FuncDecl)
			return ok && fn.Name.Name == name
		}) {
			return true
		}
	}

	return false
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

// fixErrorLiteral returns the edits that drop the trailing punctuation of a string literal and
// lowercase its first letter. They change the literal as written, so escape sequences and the
// quote style survive. No escape sequence ends in punctuation, so a trailing punctuation byte in
// the source is always a literal character. There is no fix when it would leave an empty message
// or the first letter is written as an escape.
func fixErrorLiteral(runner *rules.Runner, lit *ast.BasicLit, lower, trim bool) *rules.Edit {
	start := lit.Pos() + 1 // after the quote
	body := runner.Text(start, literalEnd(runner, lit)-1)
	kept := body

	if trim {
		kept = bytes.TrimRight(bytes.TrimRight(body, errorPunctuation), " ")
	}

	if len(kept) == 0 || lower && kept[0] == '\\' {
		return nil
	}

	var fix *rules.Edit

	if trim {
		fix = &rules.Edit{Start: runner.Offset(start) + uint32(len(kept)), End: runner.Offset(start) + uint32(len(body))}
	}

	if lower {
		r, size := utf8.DecodeRune(kept)
		at := runner.Offset(start)
		fix = &rules.Edit{Text: string(unicode.ToLower(r)), Start: at, End: at + uint32(size), Next: fix}
	}

	return fix
}

// literalEnd returns the end of a string literal in the source. The parser leaves the carriage
// returns out of the value of a raw one, which its End is computed from.
func literalEnd(runner *rules.Runner, lit *ast.BasicLit) token.Pos {
	if lit.Value[0] != '`' {
		return lit.End()
	}

	rest := runner.Text(lit.Pos()+1, runner.File.FileEnd)

	return lit.Pos() + token.Pos(len("``")+bytes.IndexByte(rest, '`'))
}
