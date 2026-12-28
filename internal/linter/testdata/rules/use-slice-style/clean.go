package other

type ids []int

const none = 0

func literals(size int) {
	_ = []int{}
	_ = []string{"a"}

	var list []int
	_ = list
}

func sized(size int) {
	_ = make([]int, size)
	_ = make([]int, 5)
	_ = make([]int, 0, size)
	_ = make([]int, 0, 10)
	_ = make([]int, none)
	_ = make([]int, len("a"))
}

// The name of a type does not say that it is a slice.
func named() {
	_ = make(ids, 0)
	_ = ids{}
}

func otherKinds() {
	_ = make(map[string]int)
	_ = make(map[string]int, 0)
	_ = make(chan []int)
	_ = make(chan int, 0)
	_ = [0]int{}
	_ = [...]int{}
}

type maker struct{}

func (maker) make(size int) []int { return nil }

func methods(m maker) {
	_ = m.make(0)
}

func ownMake(make func(int, int) []int) {
	_ = make(0, 0)
}
