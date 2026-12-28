package sample

import "io"

func plural(n int) string {
	switch n {
	default:
		return "files"
	case 1:
		return "file"
	}
}

func middle(n int) (s string) {
	switch {
	case n < 0:
		s = "negative"

	default:
		// Most of them.
		s = "small"

	case n > 10:
		s = "large" // Eleven and up.
	case n > 100:
		s = "huge"
	}

	switch n {
	case 1:
		s = "one"
	default:
	case 2:
		s = "two"
	}

	return s
}

func types(v any) int {
	switch v := v.(type) {
	default:
		return 0
	case int:
		return v
	case io.Reader:
		switch v.(type) {
		default:
			println("reader")
		case io.Writer:
			println("writer")
		}

		return 1
	}
}

// A comment between two clauses may be about any of them.
func comments(n int) {
	switch n {
	// What is left.
	default:
		println(n)
	case 1:
	}

	switch n {
	default:
		println(n)
	// The first one.
	case 1:
	}

	switch n {
	default:
		println(n)
	case 1:
		println("one")
		// The last one.
	}

	switch n {
	case 1:
		println("one")
	default: // want `move this default after the last case: it runs when no case matches, wherever it stands`
		println(n)
	case 2:
		println("two")
	}

double:
	switch n {
	default:
		println(n)
		break double
	case 2:
		n++
	}
}

// want 7 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 19 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 32 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 42 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 48 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 62 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 68 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 75 `move this default after the last case: it runs when no case matches, wherever it stands`
// want 93 `move this default after the last case: it runs when no case matches, wherever it stands`
