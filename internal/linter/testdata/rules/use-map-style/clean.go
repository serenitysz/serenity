package other

type labels map[string]string

type set[T comparable] map[T]struct{}

type point struct{}

func made(size int) {
	_ = make(map[string]int)
	_ = make(map[string]int, 0)
	_ = make(map[string]int, size)

	var counts map[string]int
	_ = counts
}

func notEmpty() map[string]int {
	return map[string]int{"a": 1}
}

// The name of a type does not say that it is a map.
func named() {
	_ = labels{}
	_ = set[int]{}
	_ = make(labels)
	_ = point{}
	_ = &point{}
}

func otherKinds() {
	_ = []int{}
	_ = [0]int{}
	_ = struct{ m map[string]int }{}
	_ = []map[string]int{{}, {}}
	_ = [...]map[string]int{{}}
}

// A call of make has no address.
func address() {
	_ = &map[string]int{}
	_ = &(map[string]int{})
}

func ownMake(make func() map[string]int) map[string]int {
	if make != nil {
		return make()
	}

	return map[string]int{}
}
