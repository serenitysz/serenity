package sample

import "net/http"

type options struct{ level int }

func used(a int, b *int, c options, d []int, e map[string]int, f func()) int {
	*b = a
	c.level = 1
	d[0]++
	e["a"] = 1

	defer f()

	return 0
}

func blank(_ int, _ string) {}

func unnamed(int, string) {}

func unwritten(n int) { panic("not implemented") }

func notYet(n int) int {
	panic("not implemented")
}

func (o options) receiver() {}

func inClosure(n int) func() int {
	return func() int { return n }
}

func inLiteral(level int, key string) (options, map[string]int, []int) {
	return options{level: level}, map[string]int{key: 1}, []int{level: 2}
}

func asKey(name string, id int) any {
	return []any{
		map[string]map[string]int{"a": {name: 1}},
		http.Header{name: nil},
		[...]string{id: "x"},
	}
}

func assigned(n int) { n = 2 }

func labels(n int) {
	switch n {
	case 1:
	}
}

func before(err error) error {
	if err != nil {
		return err
	}

	n, err := 1, error(nil)
	println(n)

	return err
}

func types[T any](n int) (total T) {
	var list [1]T
	return list[n]
}

type handler interface {
	serve(name string)
}

func external(n int)
