package other

import "sync"

// Types with a name.
type server struct {
	options options
	user    *user
	groups  map[string][]user
	done    chan struct{}
	seen    map[string]struct{}
	nothing struct{}
}

type options struct{ limit int }

type user struct{ id int }

// These show what the lock is for.
type registry struct {
	name string

	mu struct {
		sync.Mutex
		users map[string]user
	}

	stats struct {
		lock  sync.RWMutex
		count int
	}

	first struct {
		once sync.Once
		mu   sync.Mutex
		user user
	}
}

// Nothing can use a field without a name.
type padded struct {
	flag bool
	_    struct{ a, b int32 }
}

// These are for one use, so no part of them needs a name.
var defaults = struct {
	server struct{ port int }
	names  []struct{ first, last string }
}{}

func decode() int {
	var answer struct {
		data struct {
			items []struct{ id int }
		}
	}

	for _, test := range []struct {
		name string
		want struct{ code int }
	}{{name: "a"}} {
		_ = test
	}

	return len(answer.data.items)
}

func params(point struct{ at struct{ x, y int } }) (result struct{ of struct{ a int } }) {
	return result
}

// A struct in a function type, an interface or a constraint is not a field.
type (
	handler struct {
		run  func(input struct{ a int }) struct{ b int }
		some interface{ get() struct{ a int } }
	}

	getter interface {
		get(input struct{ a int }) struct{ b int }
	}

	number[T struct{ a int }] struct{ value T }

	list []struct{ a int }
)
