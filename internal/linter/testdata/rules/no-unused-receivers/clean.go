package sample

import "fmt"

type server struct {
	name  string
	level int
}

type stack[T any] struct{ items []T }

func (server) unnamed() {}

func (*server) unnamedPointer() int { return 1 }

func (_ server) blank() {}

func (stack[T]) generic() {}

func (s server) read() string { return s.name }

func (s *server) write(name string) { s.name = name }

func (s *server) pass() { show(s) }

func (s *server) method() func() string { return s.read }

func (s server) inClosure() func() int {
	return func() int { return s.level }
}

func (s *server) inDefer() {
	defer show(s)
}

func (s server) overwritten() {
	s = server{}
}

func (level server) asKey() any {
	return []any{
		map[server]int{level: 1},
		server{level: level.level},
	}
}

func (s stack[T]) size() int { return len(s.items) }

func (s *server) inPlace() { s.level++ }

// It says that the code is still to come.
func (s *server) unwritten() { panic("not implemented") }

func (s *server) notYet() int {
	panic("not implemented")
}

type shape interface {
	area(s server) int
}

func show(v any) { fmt.Println(v) }

func noReceiver(s server) {}

func (s *server) external()
