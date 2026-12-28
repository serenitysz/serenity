package sample

import (
	"fmt"
	"log"
	"sync"
)

type counter struct{ n int }

func (c *counter) Add(n int) { c.n += n }
func (c *counter) Done()     { c.n-- }

type pool struct {
	sync.WaitGroup
	wgs []sync.WaitGroup
}

func fine(wg *sync.WaitGroup, work func()) {
	wg.Go(work)
	wg.Go(func() { fmt.Println("one") })

	wg.Add(1)
	go run(wg)

	wg.Add(1)
	go wg.Wait()

	wg.Add(1)
	defer wg.Done()
}

// The arguments are read before the goroutine starts.
func arguments(wg *sync.WaitGroup, all []string) {
	for i, name := range all {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			fmt.Println(n, name)
		}(i)
	}
}

func other(wg, second *sync.WaitGroup, c *counter, p *pool) {
	c.Add(1)
	go func() {
		defer c.Done()
		fmt.Println("not a wait group")
	}()

	p.Add(1)
	go func() {
		defer p.Done()
		fmt.Println("a struct with one")
	}()

	wg.Add(1)
	go func() {
		defer second.Done()
		fmt.Println("another one")
	}()

	wg.Add(1)
	go func() {
		fmt.Println("none")
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
	}()

	wg.Add(1)
	go func() int {
		defer wg.Done()
		return len(p.wgs)
	}()
}

// Done is not always called, or not at the end.
func early(wg *sync.WaitGroup, done chan bool, all []string) {
	wg.Add(1)
	go func() {
		if len(all) == 0 {
			return
		}

		fmt.Println("one")
		wg.Done()
	}()

	wg.Add(1)
	go func() {
		defer close(done)
		fmt.Println("two")
		wg.Done()
	}()

	wg.Add(1)
	go func() {
		fmt.Println("three")
		wg.Done()
		<-done
	}()

	wg.Add(1)
	go func() {
		defer func() {
			fmt.Println("four")
			wg.Done()
		}()
		<-done
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if len(all) > 3 {
			wg.Done()
		}
	}()
}

// The function that Go gets must not panic.
func panics(wg *sync.WaitGroup, all []string) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		if len(all) == 0 {
			panic("nothing to do")
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		log.Panicln("nothing to do")
	}()
}

// Add is for something else, or for more.
func counts(wg *sync.WaitGroup, all []string, n int) {
	wg.Add(1)
	fmt.Println("in between")
	go func() {
		defer wg.Done()
		fmt.Println("one")
	}()

	wg.Add(2)
	go func() {
		defer wg.Done()
		fmt.Println("two")
	}()

	wg.Add(2)
	go func() {
		defer wg.Done()
		fmt.Println("three")
	}()
	go run(wg)

	wg.Add(n)
	go func() {
		defer wg.Done()
		fmt.Println("four")
	}()

	wg.Add(len(all) + 1)
	for _, name := range all {
		go func() {
			defer wg.Done()
			fmt.Println(name)
		}()
	}

	wg.Add(n)
	for i := 1; i < n; i++ {
		go func() {
			defer wg.Done()
			fmt.Println(i)
		}()
	}

	wg.Add(n)
	for i := 0; i < n; i += 2 {
		go func() {
			defer wg.Done()
			fmt.Println(i)
		}()
	}

	wg.Add(n)
	for i := 0; i <= n; i++ {
		go func() {
			defer wg.Done()
			fmt.Println(i)
		}()
	}

	wg.Add(len(all))
	for _, name := range all {
		if name == "" {
			continue
		}
		go func() {
			defer wg.Done()
			fmt.Println(name)
		}()
	}

	wg.Add(0)
	wg.Add(-1)

	if n > 3 {
		wg.Add(1)
	}

	wg.Add(1)
}

func shadowed(sync pool, wg pool) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		fmt.Println("one")
	}()
}

func run(wg *sync.WaitGroup) { wg.Done() }
