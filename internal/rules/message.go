package rules

import (
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/serenitysz/serenity/internal/render"
)

// part is a piece of a message: a text to copy, and the mark that comes after it.
type part struct {
	text string
	mark byte // 0 after the last one
	// next is where to go on after an option that is left out, or one that comes before the right one.
	next int
}

// messages has the parts of the message of each rule, by id, once an issue needs them.
var messages [ruleIDLimit]atomic.Pointer[[]part]

// AppendMessage appends the message of an issue to dst and returns the extended slice. A run can have
// hundreds of thousands, so it does not allocate once dst has room.
//
// RuleMetadata.Message is a text with marks for what is in the issue:
//
//   - %1 and %2 are the two texts of ArgStr1, in quotes, and %a and %b are the same without them, on one line.
//   - %n is ArgInt1, and %m is ArgInt2.
//   - [...] is left out when one of the marks in it stands for nothing: an empty text, or 0.
//   - {a|b|c} is one of the options, the one that ArgInt1 says. The first one is 0.
//
// Neither of the last two can be inside another.
func AppendMessage(dst []byte, issue *Issue) []byte {
	meta, ok := GetMetadata(issue.ID)
	if !ok {
		return append(strconv.AppendUint(append(dst, "unknown rule (id "...), uint64(issue.ID), 10), ')')
	}

	parsed := messages[issue.ID].Load()
	if parsed == nil {
		parsed = new(parseMessage(meta.Message))
		messages[issue.ID].Store(parsed)
	}

	return appendParts(dst, *parsed, issue)
}

func appendParts(dst []byte, parts []part, issue *Issue) []byte {
	first, second := SplitContext2(issue.ArgStr1)

	for i := 0; ; i++ {
		p := &parts[i]
		dst = append(dst, p.text...)

		switch p.mark {
		case 0:
			return dst
		case '1':
			dst = appendQuote(dst, first)
		case '2':
			dst = appendQuote(dst, second)
		case 'a':
			dst = appendLine(dst, first)
		case 'b':
			dst = appendLine(dst, second)
		case 'n':
			dst = strconv.AppendUint(dst, uint64(issue.ArgInt1), 10)
		case 'm':
			dst = strconv.AppendUint(dst, uint64(issue.ArgInt2), 10)
		case '[':
			for _, inside := range parts[i+1 : p.next] {
				if m := inside.mark; first == "" && (m == '1' || m == 'a') || second == "" && (m == '2' || m == 'b') ||
					issue.ArgInt1 == 0 && m == 'n' || issue.ArgInt2 == 0 && m == 'm' {
					i = p.next - 1
					break
				}
			}
		case '{':
			for n := issue.ArgInt1; n > 0 && parts[i].mark != '}'; n-- {
				i = parts[i].next - 1
			}
		case '|':
			for parts[i].mark == '|' {
				i = parts[i].next - 1
			}
		}
	}
}

// parseMessage splits a message at its marks.
func parseMessage(message string) []part {
	var all []part

	open := 0 // the part with the last [, { or |

	for {
		i := strings.IndexAny(message, "%[]{|}")
		if i < 0 {
			return append(all, part{text: message})
		}

		p := part{text: message[:i], mark: message[i]}
		message = message[i+1:]

		switch p.mark {
		case '%':
			p.mark, message = message[0], message[1:]
		case ']', '|', '}':
			all[open].next = len(all) + 1
			open = len(all)
		default:
			open = len(all)
		}

		all = append(all, p)
	}
}

// appendLine appends a text as one line, for a terminal. Code can take several, as a chain of calls does.
func appendLine(dst []byte, s string) []byte {
	for {
		line, rest, found := strings.Cut(s, "\n")
		if !found {
			return append(dst, render.Visible(s)...)
		}

		line = strings.TrimRight(line, " \t\r")
		dst = append(dst, render.Visible(line)...)

		if s = strings.TrimLeft(rest, " \t\r\n"); s != "" && !strings.HasSuffix(line, ".") {
			dst = append(dst, ' ')
		}
	}
}

// appendQuote is strconv.AppendQuote with a shortcut for printable ASCII, which it copies.
func appendQuote(dst []byte, s string) []byte {
	for i := range len(s) {
		if c := s[i]; c < ' ' || c > '~' || c == '"' || c == '\\' {
			return strconv.AppendQuote(dst, s)
		}
	}

	dst = append(dst, '"')
	dst = append(dst, s...)

	return append(dst, '"')
}

// FormatMessage returns the message of an issue.
func FormatMessage(issue Issue) string {
	return string(AppendMessage(nil, &issue))
}
