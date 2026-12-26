package linter

import (
	"bytes"
	"os"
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

// dropGenerated removes the generated files from a package that is about to be parsed, and
// returns their sources: always-prefer-const has to know which names they use. A package
// without generated files comes back as it is.
func (l *Linter) dropGenerated(inputs []packageInput) (kept []packageInput, generated [][]byte) {
	if l.lintGenerated {
		return inputs, nil
	}

	for i := range inputs {
		if !isGenerated(inputs[i].Src) {
			if generated != nil {
				kept = append(kept, inputs[i])
			}

			continue
		}

		if generated == nil {
			kept = append(make([]packageInput, 0, len(inputs)-1), inputs[:i]...)
		}

		generated = append(generated, inputs[i].Src)
	}

	if generated == nil {
		return inputs, nil
	}

	return kept, generated
}

// readInputs reads files that take no part in the cache, so they need no stamps or hashes. A
// file it cannot read keeps a nil source: parsing reads it again and reports the error.
func readInputs(paths []string) []packageInput {
	inputs := make([]packageInput, len(paths))

	for i, path := range paths {
		inputs[i].Path = path
		inputs[i].Src, _ = os.ReadFile(path)
	}

	return inputs
}

// usesName reports whether an identifier spelled name may occur in any of the sources. It
// also finds it in comments and strings.
func usesName(sources [][]byte, name string) bool {
	word := []byte(name)

	for _, src := range sources {
		for {
			i := bytes.Index(src, word)
			if i < 0 {
				break
			}

			end := i + len(word)
			if (i == 0 || !isIdentByte(src[i-1])) && (end == len(src) || !isIdentByte(src[end])) {
				return true
			}

			src = src[end:]
		}
	}

	return false
}

// isIdentByte reports whether c can be part of an identifier. Every byte of a non-ASCII
// character counts: the ones that are not letters cannot touch an identifier in valid code.
func isIdentByte(c byte) bool {
	return c == '_' || c >= utf8.RuneSelf ||
		'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}
