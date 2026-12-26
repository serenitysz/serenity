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
