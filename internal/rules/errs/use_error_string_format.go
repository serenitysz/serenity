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

// UseErrorStringFormat returns the check for the message of an error that starts with a capital letter, or
// ends with punctuation or a newline. functions has the names of others that take one. No one but the author
// reads those of a test.
func UseErrorStringFormat(functions []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		call := node.(*ast.CallExpr)

		for _, arg := range call.Args[:min(messagePlaces(call, functions), len(call.Args))] {
			if lit, ok := arg.(*ast.BasicLit); ok && lit.Kind == token.STRING && !runner.IsTest() {
				checkErrorMessage(runner, lit)
				return
			}
		}
	}
}

// messagePlaces returns how many of the first arguments of a call can be the message of an error, by the name of
// its function: one of the standard library, of a package such as github.com/pkg/errors, or of functions.
func messagePlaces(call *ast.CallExpr, functions []string) int {
	const first, afterError = 1, 2

	if rules.IsErrorConstructor(call) {
		return first
	}

	if fn, ok := call.Fun.(*ast.SelectorExpr); ok && isIdent(fn.X, "errors") {
		switch fn.Sel.Name {
		case "Errorf":
			return first
		case "Wrap", "Wrapf", "WithMessage", "WithMessagef":
			return afterError
		}
	}

	if slices.ContainsFunc(functions, func(name string) bool { return isCalled(call.Fun, name) }) {
		return afterError
	}

	return 0
}

// isCalled reports whether the code has a name for a function, such as fail or fail.New.
func isCalled(fun ast.Expr, name string) bool {
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		pkg, fn, _ := strings.Cut(name, ".")
		return sel.Sel.Name == fn && isIdent(sel.X, pkg)
	}

	return isIdent(fun, name)
}

func checkErrorMessage(runner *rules.Runner, lit *ast.BasicLit) {
	const (
		both = iota // what the options of the message of the rule are for
		onlyStart
		onlyEnd
	)

	var problem uint32

	msg, _ := strconv.Unquote(lit.Value) // the parser accepts no other one
	kept, capitalized := withoutEnd(msg), startsCapitalized(runner, msg)

	switch {
	case capitalized && kept != msg:
		problem = both
	case capitalized:
		problem = onlyStart
	case kept != msg:
		problem = onlyEnd
	default:
		return
	}

	issue := rules.Issue{ArgStr1: rules.PackContext2(msg, rules.CurrentFunctionName(runner)), ArgInt1: problem}
	runner.ReportFixable(lit.Pos(), issue, fixErrorLiteral(runner, lit, msg[len(kept):], capitalized))
}

// punctuation leaves out the question mark: did you mean --config? is a fine message.
const punctuation = ".!:;"

// withoutEnd returns msg without the punctuation and the newlines at its end. Three dots after some text say
// that it was cut, and signs after a space are what the message is about, as in separated by ; so both stay.
func withoutEnd(msg string) string {
	for {
		if line := strings.TrimRight(msg, "\n"); line != msg {
			msg = strings.TrimRight(line, " \n")
		}

		text := strings.TrimRight(msg, punctuation)
		if text == msg || strings.HasSuffix(text, " ") || text != "" && strings.HasSuffix(msg, "...") {
			return msg
		}

		msg = text
	}
}

// startsCapitalized reports whether msg starts with a capital letter that is not part of an
// initialism or a name. Like staticcheck's ST1005, a first word with another capital letter
// or a digit after its first letter (HTTP, JSONError, GitHub, IPv6), with a dot, underscore
// or parenthesis in it (os.Open, Read()), or that names a type, function or method of the package
// keeps its case. So does a name of several words, such as Version Negotiation, but not an article before one.
func startsCapitalized(runner *rules.Runner, msg string) bool {
	first, size := utf8.DecodeRuneInString(msg)
	if !unicode.IsUpper(first) {
		return false
	}

	word, rest := msg, ""
	if i := strings.IndexFunc(msg, unicode.IsSpace); i >= 0 {
		word, rest = msg[:i], strings.TrimSpace(msg[i:])
	}

	// The pronoun I, alone or in a contraction such as I'm, is always capitalized.
	if first == 'I' && (len(word) == size || word[size] == '\'' || strings.HasPrefix(word[size:], "’")) {
		return false
	}

	for _, r := range strings.TrimRight(word[size:], punctuation) {
		if unicode.IsUpper(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '(' {
			return false
		}
	}

	next, _ := utf8.DecodeRuneInString(rest)
	if unicode.IsUpper(next) && word != "A" && word != "An" && word != "The" {
		return false
	}

	name := strings.TrimRightFunc(word, unicode.IsPunct)

	// Any package with a type of error has a method called Error.
	return !isProperName(name) && (name == "Error" || !declaredInPackage(runner, name))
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

// fixErrorLiteral returns the edits that drop the end of the message in a string literal, and that write
// its first letter in lower case. They change the literal as written, so escape sequences and the quote
// style survive. There is no fix when it would leave an empty message, or when an escape sequence stands
// for the first letter or for some of the punctuation.
func fixErrorLiteral(runner *rules.Runner, lit *ast.BasicLit, end string, lower bool) *rules.Edit {
	start := lit.Pos() + 1 // after the quote
	body := runner.Text(start, literalEnd(runner, lit)-1)
	kept := body

	for i := len(end); i > 0; i-- {
		char := end[i-1 : i]
		if char == "\n" && lit.Value[0] == '"' {
			char = `\n`
		}

		var ok bool
		if kept, ok = bytes.CutSuffix(kept, []byte(char)); !ok {
			return nil
		}

		kept = bytes.TrimSuffix(kept, []byte("\r")) // before a line break in a raw string
	}

	if len(kept) == 0 || lower && kept[0] == '\\' {
		return nil
	}

	var fix *rules.Edit

	if end != "" {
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
