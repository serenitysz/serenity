package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// blankComments turns JSON with comments into JSON: it overwrites // and /* */ comments,
// trailing commas and a byte order mark with spaces. Every other byte keeps its offset, and
// every line its number, so errors point at the file as written. What is not valid stays, for
// the JSON decoder to report.
func blankComments(data []byte) {
	if bytes.HasPrefix(data, []byte("\ufeff")) {
		blank(data[:len("\ufeff")])
	}

	comma := -1     // the offset of a comma with nothing but blanks and comments after it
	last := byte(0) // the last byte that is not a blank or in a comment

	for i := 0; i < len(data); i++ {
		switch c := data[i]; c {
		case ' ', '\t', '\n', '\r':
			continue
		case '/':
			if n := commentLength(data[i:]); n > 0 {
				blank(data[i : i+n])
				i += n - 1

				continue
			}
		case '"':
			i += stringLength(data[i:]) - 1
		case ']', '}':
			if comma >= 0 {
				data[comma] = ' '
			}
		}

		comma = -1

		// A comma is a trailing one only after a value.
		if c := data[i]; c == ',' && last != 0 && bytes.IndexByte([]byte("[{,:"), last) < 0 {
			comma = i
		}

		last = data[i]
	}
}

// blank overwrites everything but line breaks with spaces.
func blank(data []byte) {
	for i, c := range data {
		if c != '\n' && c != '\r' {
			data[i] = ' '
		}
	}
}

// commentLength returns the length of the comment data starts with, without the line break
// that ends a // comment, or 0 when there is none or it has no end.
func commentLength(data []byte) int {
	switch {
	case bytes.HasPrefix(data, []byte("//")):
		if n := bytes.IndexByte(data, '\n'); n >= 0 {
			return n
		}

		return len(data)
	case bytes.HasPrefix(data, []byte("/*")):
		if n := bytes.Index(data[len("/*"):], []byte("*/")); n >= 0 {
			return len("/*") + n + len("*/")
		}
	}

	return 0
}

// stringLength returns the length of the JSON string data starts with, quotes included.
func stringLength(data []byte) int {
	for i := 1; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}

	return len(data)
}

// errorPosition returns path:line:column for an error of the JSON decoder, or path when the
// error has no position.
func errorPosition(path string, data []byte, err error) string {
	var (
		syntax   *json.SyntaxError
		mismatch *json.UnmarshalTypeError
		offset   int64
	)

	switch {
	case errors.As(err, &syntax):
		offset = syntax.Offset
	case errors.As(err, &mismatch):
		offset = mismatch.Offset
	default:
		return path
	}

	// The decoder counts the bytes it read, the wrong one included.
	before := data[:max(0, min(int(offset), len(data))-1)]
	line := bytes.Count(before, []byte("\n")) + 1
	column := len(before) - bytes.LastIndexByte(before, '\n')

	return fmt.Sprintf("%s:%d:%d", path, line, column)
}
