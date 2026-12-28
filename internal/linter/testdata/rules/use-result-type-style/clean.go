package other

type point struct{ x, y int }

func none() {}

func one() int { return 1 }

func oneName() (n int) { return 1 }

func unnamed() (int, int) { return 1, 2 }

func full() (low int, high int) { return 1, 2 }

func differ() (n int, err error) { return 1, nil }

func onLines() (
	low int,
	high int,
) {
	return 1, 2
}

// The parameters have a rule of their own.
func params(low, high int) {}

type getter interface {
	get(name, group string) (value string, ok bool)
}
