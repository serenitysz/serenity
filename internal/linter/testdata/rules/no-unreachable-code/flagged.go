package sample

import (
	"log"
	"os"
	"runtime"
	"testing"
)

func after(n int, list []int, ch chan int) int {
	for i := range list {
		if i == 1 {
			continue
			println(i) // want `this code never runs, because of the continue above it`
			println(i)
		}

		if i == 2 {
			break
			println(i) // want `this code never runs, because of the break above it`
		}

		if i == 3 {
			goto end
			println(i) // want `this code never runs, because of the goto above it`
		}
	}

end:
	switch n {
	case 1:
		return 1
		n++ // want `this code never runs, because of the return above it`
	case 2:
		panic("two")
		return 2 // want `this code never runs, because of the call of panic above it`
	case 3:
		os.Exit(3)
		n++ // want `this code never runs, because of the call of os.Exit above it`
	case 4:
		log.Fatalf("four")
		println(n) // want `this code never runs, because of the call of log.Fatalf above it`
	}

	select {
	case <-ch:
		return 1
		return 2 // want `this code never runs, because of the return above it`
	}

	return 0 // want `this code never runs, because of the statement above it`
}

func ways(n int) int {
	if n > 0 {
		return 1
	} else if n < 0 {
		return 2
	} else {
		panic("zero")
	}

	return n // want `this code never runs, because of the statement above it`
}

func forever(t *testing.T) {
	func() {
		for {
			println("again")
		}

		println("never") // want `this code never runs, because of the statement above it`
	}()

	t.Fatal("stop")
	t.Log("never") // want `this code never runs, because of the call of t.Fatal above it`
}

func leaves() {
	{
		runtime.Goexit()
	}

	println("never") // want `this code never runs, because of the call of runtime.Goexit above it`
}

func choices(n int) int {
	switch {
	case n > 1:
		return 1
	case n > 2:
		fallthrough
	default:
		return 3
	}

	return 4 // want `this code never runs, because of the statement above it`
}
