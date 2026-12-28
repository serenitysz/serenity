package sample

import (
	"context"
	"net/http"
)

type server struct{ name string }

func one(a int) {} // want `parameter "a" is not used; remove it, or call it _`

func two(a, b int, c string) string { // want `parameter "b" is not used; remove it, or call it _` `parameter "c" is not used; remove it, or call it _`
	return string(rune(a))
}

func (s *server) handle(w http.ResponseWriter, r *http.Request) { // want `parameter "r" is not used; remove it, or call it _`
	w.WriteHeader(http.StatusOK)
}

var inVariable = func(n int) int { return 1 } // want `parameter "n" is not used; remove it, or call it _`

func literals(n int) { // want `parameter "n" is not used; remove it, or call it _`
	call(func(n int) int { return n })
	call(func(m int) int { return 2 }) // want `parameter "m" is not used; remove it, or call it _`
}

func call(fn func(int) int) { fn(1) }

// Other things with the name of a parameter do not use it.
func names(name string, in server) server { // want `parameter "name" is not used; remove it, or call it _`
	println(in.name)

name:
	for {
		break name
	}

	return server{name: "other"}
}

func hides(n int, ctx context.Context) int { // want `parameter "n" is not used; remove it, or call it _` `parameter "ctx" is not used; remove it, or call it _`
	{
		n := 1
		println(n)
	}

	for n := range 10 {
		println(n)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	<-ctx.Done()

	return 0
}

func variadic(first int, rest ...int) int { return first } // want `parameter "rest" is not used; remove it, or call it _`

func panics(code int) { // want `parameter "code" is not used; remove it, or call it _`
	println("no")
	panic("no")
}
