package sample

func different(n int) int {
	if n < 0 {
		return -1
	} else if n == 0 {
		return 0
	} else {
		return 1
	}
}

// The comments say why each one is there.
func commented(n int) int {
	switch n {
	case 1:
		// the old format
		return 1
	case 2:
		// the new one
		return 1
	case 3:
		return 1 // nobody uses it
	case 4:
		return 1 // everybody does
	}

	if n < 0 {
		// not a number of a page
		return 0
	} else if n > 100 {
		// too many
		return 0
	}

	return 2
}

// The order matters in these, so that the same twice can say something else.
func ordered(r rune) bool {
	switch {
	case r == '_':
		return true
	case 'a' <= r && r <= 'z':
		return true
	}

	if r == ' ' {
		return true
	} else if r == '-' {
		return false
	} else if r == '.' {
		return true
	}

	return false
}

func names(a, b any) string {
	if s, ok := a.(string); ok {
		return s
	} else if s, ok := b.(string); ok {
		return s
	}

	switch v := a.(type) {
	case int:
		return show(v)
	case bool:
		return show(v)
	}

	return ""
}

func show(v any) string { return "" }

func empty(n int) {
	switch n {
	case 1:
	case 2:
	case 3:
		println(n)
		fallthrough
	case 4:
		println(n)
		fallthrough
	default:
		println(n)
	}

	if n > 1 {
	} else {
	}
}
