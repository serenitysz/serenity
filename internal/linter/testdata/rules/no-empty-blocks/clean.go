package sample

type empty struct{}

type anything interface{}

func explained() {
	// Nothing to release.
}

func inline(events chan empty) {
	for range events { /* drain the channel */
	}
}

func full(kind int) int {
	switch kind {
	case 0:
	default:
		return kind
	}

	return 0
}

func external() int

// An empty select blocks forever.
func forever() {
	select {}
}

// An empty function is a value of its own, or what an interface asks for.
type quiet struct{ done func() }

func (quiet) Close() {}

func noop() {}

var callback = func() {}

// The work of these loops is in their headers, or in what they receive.
func loops(next func() bool, events chan empty, seq func(func(int) bool), q quiet) (last int) {
	for next() {
	}

	for last = 1; last < 100; last *= 2 {
	}

	for range events {
	}

	for range seq {
	}

	for last = range []int{1, 2} {
	}

	func() {}()

	return last
}

type cursor struct{ next func(*int) bool }

func calls(c *cursor, process func() bool) {
	n := 0
	for c.next(&n) {
	}

	for process() {
	}

	for process() || n > 0 {
	}

	if process() {
		// Nothing else to do.
	} else {
		n++
	}

	go process()
	select {}
}
