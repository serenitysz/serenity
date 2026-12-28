package sample

type store[T any] struct{ items []T }

func none() {}

func one() error { return nil }

func atLimit() (int, string, error) { return 0, "", nil }

func named() (width, height int, err error) { return }

// Parameters are what max-params is about.
func params(a, b, c, d, e int) (int, bool) { return a + b + c + d + e, true }

// One result can hold several values.
func (s store[T]) parts() (struct{ a, b, c, d int }, [4]T, func() (int, int, int, int)) {
	return struct{ a, b, c, d int }{}, [4]T{}, nil
}

// The interfaces of image/color and database/sql ask for these, so nobody can change them.
func (s store[T]) RGBA() (r, g, b, a uint32) { return }

func (s *store[T]) Decompose(buf []byte) (form byte, negative bool, coefficient []byte, exponent int32) {
	return
}

func external() (a, b, c int)

// Function literals, types and the methods of an interface are not checked.
var literal = func() (a, b, c, d int) { return }

type source interface {
	read() (a, b, c, d int)
}

type reader func() (a, b, c, d int)
