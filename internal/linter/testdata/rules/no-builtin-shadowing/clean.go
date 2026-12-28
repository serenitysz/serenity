package sample

import "fmt"

type store struct {
	len, cap int
	new      func(copy2 string)
}

type closer interface {
	close()
	print(text string)
}

func (s *store) copy() store { return *s }

func (s *store) delete(key string) { s.len = len(key) }

func assign(length int) {
	length = max2(length)
	fmt.Println(length, min(1, 2))

	real := fmt.Sprint // @serenity-ignore no-builtin-shadowing: the name of the thing
	real()

len:
	for {
		break len
	}
}

func max2(n int) int { return n }

// Without a body, a name hides nothing.
type grower func(cap int) (new int)

type growing interface {
	Grow(cap, len int) (new int)
}

func grow(cap int) (new int)

func with(grow func(cap int) (new int)) {}
