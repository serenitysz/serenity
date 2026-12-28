package render

import (
	"os"
	"strings"
	"unicode"
)

// Quote returns an argument as a shell needs it, for a command that a person copies.
func Quote(arg string) string {
	const backslash = '\\' // of a path on Windows, where no quotes keep it from being more

	special := func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != os.PathSeparator && !strings.ContainsRune("-_./,:=@+~", r)
	}

	switch {
	case arg != "" && arg[0] != '~' && !strings.ContainsFunc(arg, special):
		return arg
	case strings.ContainsAny(arg, "\"$`!") || os.PathSeparator != backslash && strings.ContainsRune(arg, backslash):
		return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	default:
		return `"` + arg + `"`
	}
}
