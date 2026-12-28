package naming

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Initialisms are the short forms, such as ID and URL, that a name has in one case.
type Initialisms struct {
	// Off is set when any case is fine.
	Off bool
	// Allow has the ones that can be in any case, and Words more of them.
	Allow, Words []string
}

// has reports whether a word is an initialism, in any case.
func (i *Initialisms) has(word string) bool {
	is := func(other string) bool { return strings.EqualFold(other, word) }

	return !i.Off && (IsInitialism(word) || slices.ContainsFunc(i.Words, is)) && !slices.ContainsFunc(i.Allow, is)
}

// How many letters the ones that IsInitialism knows have.
const (
	shortestInitialism = 2
	longestInitialism  = 5
)

// IsInitialism reports whether a word is one of the usual initialisms, those of golint.
func IsInitialism(word string) bool {
	if len(word) < shortestInitialism || len(word) > longestInitialism {
		return false
	}

	var upper [longestInitialism]byte

	for i := range len(word) {
		c := word[i]
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
		}

		upper[i] = c
	}

	switch string(upper[:len(word)]) {
	case "ACL", "API", "ASCII", "CPU", "CSS", "DNS", "EOF", "GUID", "HTML", "HTTP", "HTTPS", "ID", "IDS", "IP",
		"JSON", "LHS", "QPS", "RAM", "RHS", "RPC", "SLA", "SMTP", "SQL", "SSH", "TCP", "TLS", "TTL", "UDP", "UI",
		"UID", "UUID", "URI", "URL", "UTF8", "VM", "XML", "XMPP", "XSRF", "XSS":
		return true
	}

	return false
}

// nextWord returns the end of the word of name that starts at an offset: words end at a _, and where a
// character that is not in lower case comes after one that is.
func nextWord(name string, start int) int {
	before, size := utf8.DecodeRuneInString(name[start:])

	for i, r := range name[start+size:] {
		if r == '_' || unicode.IsLower(before) && !unicode.IsLower(r) {
			end := start + size + i
			if r == '8' && strings.EqualFold(name[start:end], "UTF") {
				end++ // the only initialism with a digit
			}

			return end
		}

		before = r
	}

	return len(name)
}

// inCase returns a word as it is in a name in camel case, where first is set for the word that the name
// starts with.
func (i *Initialisms) inCase(word string, first bool) string {
	r, _ := utf8.DecodeRuneInString(word)

	switch {
	case i.has(word) && first && unicode.IsLower(r):
		return strings.ToLower(word)
	case i.has(word) && strings.EqualFold(word, "IDs"):
		return "IDs"
	case i.has(word):
		return strings.ToUpper(word)
	case first:
		return word
	default:
		return title(word)
	}
}

// goName returns a name in camel case, with its initialisms in one case.
func (i *Initialisms) goName(name string) string { return i.camelCase(name, false) }

// camelCase is goName, but writes the first word in lower case when small is set.
func (i *Initialisms) camelCase(name string, small bool) string {
	var b strings.Builder

	trimmed := strings.TrimLeft(name, "_")
	b.WriteString(name[:min(1, len(name)-len(trimmed))])

	shouts := shouts(strings.TrimRight(trimmed, "_"))

	for start := 0; start < len(trimmed); {
		if trimmed[start] == '_' {
			// Two numbers still need something between them.
			next := strings.TrimLeft(trimmed[start:], "_")
			if isDigit(b.String()[b.Len()-1:]) && isDigit(next) {
				b.WriteByte('_')
			}

			start = len(trimmed) - len(next)

			continue
		}

		end := nextWord(trimmed, start)
		if small && start == 0 {
			end = firstWord(trimmed[:end])
		}

		word := trimmed[start:end]

		switch {
		case small && start == 0:
			word = strings.ToLower(word)
		case shouts && !i.has(word):
			word = title(strings.ToLower(word))
		}

		b.WriteString(i.inCase(word, start == 0))
		start = end
	}

	return b.String()
}

// shouts reports whether a name is as they are in other languages, such as MAX_SIZE. In TLS1_3 the
// underscore is only between two numbers.
func shouts(name string) bool {
	for i := range len(name) {
		if name[i] == '_' && !(isDigit(name[i-1:]) && isDigit(name[i+1:])) {
			return strings.ToUpper(name) == name
		}
	}

	return false
}

func isDigit(text string) bool { return text != "" && '0' <= text[0] && text[0] <= '9' }

// title returns a word with its first letter in upper case.
func title(word string) string {
	r, size := utf8.DecodeRuneInString(word)
	if !unicode.IsLower(r) {
		return word
	}

	return string(unicode.ToUpper(r)) + word[size:]
}
