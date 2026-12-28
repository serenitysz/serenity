package sample

import (
	"log"
	"os"
	"testing"
)

func needed(n int) int {
	if n == 1 {
		os.Exit(1)
		return 1
	}

	if n == 2 {
		log.Fatal("two")
		panic("unreachable")
	}

	log.Println("on")

	return n
}

func labels(n int) int {
	goto end

again:
	n++

end:
	if n < 10 {
		goto again
	}

	return n
}

func loops(list []int, ch chan int) int {
	for {
		if len(list) > 0 {
			break
		}
	}

	for len(list) > 0 {
		return 1
	}

out:
	for {
		switch {
		case len(list) > 1:
			break out
		default:
			return 1
		}
	}

	for {
		select {
		case <-ch:
			break
		default:
			break
		}

		return 1
	}
}

func switches(n int, v any, ch chan int) int {
	switch n {
	case 1:
		return 1
	case 2:
		return 2
	}

	switch n {
	case 1:
		if n > 1 {
			break
		}

		return 1
	default:
		return 2
	}

	switch v.(type) {
	case int:
		return 1
	default:
	}

	select {
	case <-ch:
	case ch <- 1:
		return 1
	}

	if n > 1 {
		return 1
	} else if n > 2 {
		return 2
	}

	defer func() { panic("later") }()

	return 0
}

type exiter struct{}

func (exiter) Exit(code int) {}

func shadowed(os exiter, t *testing.T) {
	os.Exit(1)
	t.Skip("on")
	println("runs")
}

// This panic is another one than Go has.
func ownPanic(panic func(string)) {
	panic("not really")
	println("still here")
}
