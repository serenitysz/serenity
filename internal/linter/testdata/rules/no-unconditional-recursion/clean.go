package sample

import (
	"os"
	"time"
)

func factorial(n int) int {
	if n <= 1 {
		return 1
	}

	return n * factorial(n-1)
}

func either(n int) bool { return n == 0 || either(n-1) }

func both(n int) bool { return n > 0 && both(n-1) }

func each(list []int) {
	for range list {
		each(list[1:])
	}
}

func after(n int) {
	for i := 0; i < n; after(i) {
		i++
	}
}

func leaves(n int) {
	for {
		if n > 1 {
			break
		}

		leaves(n + 1)
	}
}

func exits(ok bool) {
	if ok {
		os.Exit(1)
	}

	exits(ok)
}

func panics(ok bool) {
	switch {
	case ok:
		panic("no")
	}

	panics(ok)
}

// It starts the next one and ends.
func tick() {
	time.Sleep(time.Second)

	go tick()
	time.AfterFunc(time.Second, tick)
}

func later() func() {
	return func() { later() }
}

type shape struct{ inner *shape }

func (s *shape) area() int { return s.inner.area() }

func (s shape) other(o shape) int { return o.other(s) }

func (s shape) name() string { return name() }

func name() string { return "" }

func shadowed(shadowed func()) { shadowed() }

func inIf() int {
	if inIf := later(); inIf != nil {
		inIf()
	} else if inIf := factorial; inIf(3) > 2 {
		return 1
	}

	return 0
}

func inCondition(n int) bool {
	if inCondition := either; inCondition(n) {
		return true
	}

	return false
}

func inSwitch(n int) {
	switch inSwitch := either; inSwitch(n) {
	case true:
	}
}

func inLoop(n int) {
	for inLoop := either; inLoop(n); n-- {
	}
}

func inLiteral() {
	func(inLiteral func()) { inLiteral() }(outside)
}

func inResult() {
	func() (inResult func()) {
		inResult()
		return nil
	}()
}

func (s shape) inOther(o shape) bool {
	if s := o; s.inOther(o) {
		return true
	}

	return false
}

func outside()

// This one is not done yet: it has no receiver.
func () later() { shape.later() }
