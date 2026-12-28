package comments

import (
	"go/ast"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/serenitysz/serenity/internal/rules"
)

// UseCommentSpacing returns the check for comments such as //text, but for those that start with one of allow.
// It only reports what is for people for sure: //name has no space when it is for a tool, and when it is code
// that somebody turned off.
func UseCommentSpacing(allow []string) rules.Check {
	return func(runner *rules.Runner, node ast.Node) {
		file := node.(*ast.File)

		for _, group := range file.Comments {
			for _, comment := range group.List {
				text, isLine := strings.CutPrefix(comment.Text, "//")
				if first, _ := utf8.DecodeRuneInString(text); !isLine || !unicode.IsLetter(first) {
					continue
				}

				if hasPrefix(text, allow) || !isProse(text) || isPreamble(file, group) {
					continue
				}

				at := runner.Offset(comment.Slash) + uint32(len("//"))
				runner.ReportFixable(comment.Slash, rules.Issue{}, &rules.Edit{Text: " ", Start: at, End: at})
			}
		}
	}
}

func hasPrefix(text string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(text, prefix) })
}

// isPreamble reports whether a comment is the C code of a file that uses cgo.
func isPreamble(file *ast.File, comment *ast.CommentGroup) bool {
	return slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool {
		return rules.ImportPath(spec) == "C" && comment.End() < spec.Pos()
	})
}

var (
	// marks start a comment about work that is left.
	marks = []string{"TODO", "FIXME", "XXX", "HACK", "BUG", "NOTE"}
	// toolWords start a comment for a tool, besides those that have a : in their first word.
	toolWords = []string{
		"nolint", "nosec", "noinspection", "line", "export", "extern", "sys", "sysnb", "region", "endregion",
	}
	// proseWords are in most sentences, and hardly ever names in code.
	proseWords = strings.Fields(`the is are was were be been to of that this with not should when will would can
		cannot can't don't doesn't isn't has have because than then there which we you they its it's only must
		could does into an if so`)
	// codeWords come before or after a name in code.
	codeWords = strings.Fields(`case chan const defer func go goto import interface map package range return
		select struct switch type var any bool byte char double error float int long rune short signed static
		string uint uintptr unsigned void true false nil iota`)
)

// isProse reports whether a comment, without its //, is a text for people: it has three words without a comma
// between them, and one of these is a usual one, or the text has nothing but words that are not of the language.
func isProse(text string) bool {
	starts := func(word string) bool { return startsWith(text, word) }
	if slices.ContainsFunc(marks, starts) {
		return true
	}

	first, _, _ := strings.Cut(text, " ")
	if strings.Contains(strings.TrimRight(first, ":"), ":") || slices.ContainsFunc(toolWords, starts) || isCode(text) {
		return false
	}

	const enough = 3

	text, _, _ = strings.Cut(text, " //")

	var (
		inRow, longest  int
		isUsual, quoted bool
		onlyWords       = true
	)

	for part := range strings.FieldsSeq(text) {
		quotes := strings.Count(part, `"`) + strings.Count(part, "`")
		inQuotes := quoted || quotes > 0
		quoted = quoted != (quotes&1 == 1) // an odd number opens or closes

		word := strings.ToLower(strings.Trim(part, ".,:;!?()0123456789"))

		switch {
		case word == "":
			continue // a number, which can be between words
		case inQuotes || !isWord(word):
			inRow, isUsual, onlyWords = 0, false, false
			continue
		case slices.Contains(codeWords, word):
			onlyWords = false
		case strings.ContainsFunc(word, isIdeogram):
			return true
		}

		inRow++
		longest = max(longest, inRow)
		isUsual = isUsual || slices.Contains(proseWords, word)

		if inRow >= enough && isUsual {
			return true
		}

		if strings.HasSuffix(part, ",") {
			inRow, isUsual = 0, false
		}
	}

	return onlyWords && longest >= enough
}

// isCode reports whether a text has what sentences do not: an assignment, columns, or the end of a statement.
func isCode(text string) bool {
	if strings.ContainsAny(text[len(text)-1:], ";{}") || strings.Contains(strings.ReplaceAll(text, ".  ", ". "), "  ") {
		return true
	}

	return slices.ContainsFunc([]string{"\t", "/*", ":=", " = "}, func(sign string) bool {
		return strings.Contains(text, sign)
	})
}

// isWord reports whether a text that is not empty has only letters, but for those of don't and non-empty.
func isWord(text string) bool {
	for i, r := range text {
		if !unicode.IsLetter(r) && (i == 0 || !strings.ContainsRune("'’-", r)) {
			return false
		}
	}

	return true
}

// isIdeogram reports whether a letter is of a language that writes sentences without spaces.
func isIdeogram(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
