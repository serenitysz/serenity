package linter

import (
	"bytes"
	"slices"
	"unicode/utf8"
)

// The line that marks a generated file, https://go.dev/s/generatedcode.
const (
	generatedPrefix = "// Code generated "
	generatedSuffix = " DO NOT EDIT."
)

var (
	byteOrderMark = []byte("\uFEFF")
	commentEnd    = []byte("*/")
)

// isGenerated reports what ast.IsGenerated reports for the parsed file, from its bytes: a
// comment before the package clause has the line "// Code generated ... DO NOT EDIT.". It
// reads comments and white space only, so it stops at the package clause, and it does not
// allocate.
func isGenerated(src []byte) bool {
	src = bytes.TrimPrefix(src, byteOrderMark)

	for len(src) > 1 {
		switch src[0] {
		case ' ', '\t', '\n', '\r':
			src = src[1:]
			continue
		case '/':
		default:
			return false
		}

		switch src[1] {
		case '/':
			line, rest, _ := bytes.Cut(src, newline)
			if isGeneratedLine(line) {
				return true
			}

			src = rest
		case '*':
			body, rest, closed := bytes.Cut(src[len(commentEnd):], commentEnd)
			if !closed {
				return false
			}

			if hasGeneratedLine(body) {
				return true
			}

			src = rest
		default:
			return false
		}
	}

	return false
}

var newline = []byte{'\n'}

// hasGeneratedLine looks for the marker among the lines of a /* */ comment, where
// ast.IsGenerated accepts it too. The first line starts with /* and the last one ends with
// */, so neither can be the marker.
func hasGeneratedLine(body []byte) bool {
	_, body, _ = bytes.Cut(body, newline)

	for {
		line, rest, more := bytes.Cut(body, newline)
		if !more {
			return false
		}

		if isGeneratedLine(line) {
			return true
		}

		body = rest
	}
}

// isGeneratedLine compares a line with the marker. The scanner drops carriage returns from
// comments, wherever they are, so they do not count here either.
func isGeneratedLine(line []byte) bool {
	start := 0

	for i := range len(generatedPrefix) {
		for start < len(line) && line[start] == '\r' {
			start++
		}

		if start == len(line) || line[start] != generatedPrefix[i] {
			return false
		}

		start++
	}

	end := len(line)

	for i := len(generatedSuffix) - 1; i >= 0; i-- {
		for end > start && line[end-1] == '\r' {
			end--
		}

		if end == start || line[end-1] != generatedSuffix[i] {
			return false
		}

		end--
	}

	return true
}

// usesName reports whether an identifier spelled name may occur in any of the sources. It
// also finds it in comments and strings.
func usesName(sources [][]byte, name string) bool {
	return slices.ContainsFunc(sources, func(src []byte) bool { return indexWord(src, []byte(name)) >= 0 })
}

// indexWord returns the index of the first word in src that is not part of a longer one, or -1.
func indexWord(src, word []byte) int {
	for from := 0; ; {
		i := bytes.Index(src[from:], word)
		if i < 0 {
			return -1
		}

		start := from + i
		end := start + len(word)

		if (start == 0 || !isIdentByte(src[start-1])) && (end == len(src) || !isIdentByte(src[end])) {
			return start
		}

		from = end
	}
}

// isIdentByte reports whether c can be part of an identifier. Every byte of a non-ASCII
// character counts: the ones that are not letters cannot touch an identifier in valid code.
func isIdentByte(c byte) bool {
	return c == '_' || c >= utf8.RuneSelf ||
		'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
