package sample

const attempts = 3

// Other packages and the -X flag of the linker can set an exported variable.
var Version = "dev"

// Only literals are considered.
var total = attempts * 2

type level int

func (l *level) raise() { *l++ }

func next() int {
	counter++

	return counter + total
}

func locals(read func(*int)) int {
	var assigned = 1
	assigned = attempts

	var addressed = 2
	read(&addressed)

	var captured = 3
	func() { captured-- }()

	// raise takes its address.
	var called level = 4
	called.raise()

	var unset int

	return assigned + addressed + captured + int(called) + unset
}

type (
	boxed   interface{}
	aliased = boxed
)

// No constant can have the type of an interface.
var (
	anything any         = 5
	literal  interface{} = "x"
	named    aliased     = 1.5
)

type set[K comparable] struct{ keys []K }

// Nor that of a type parameter.
func (s *set[K]) values() (any, any, any) {
	var local any = 'x'

	return local, []any{anything, literal, named}, s.keys
}

func one[T ~int | ~float64]() T {
	var unit T = 1

	return unit
}

type bits[T ~uint8 | ~uint16] struct{ all T }

func (b bits[T]) low() T {
	var mask T = 1

	return b.all & mask
}
