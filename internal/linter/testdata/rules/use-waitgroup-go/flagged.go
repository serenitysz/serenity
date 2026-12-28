package sample

import (
	"fmt"
	"sync"
)

type server struct {
	wg    sync.WaitGroup
	group *sync.WaitGroup
	jobs  []func()
	done  chan bool
}

func (s *server) start(all []string) {
	var wg sync.WaitGroup

	wg.Add(1) // want `use wg.Go, which calls wg.Add and wg.Done itself`
	go func() {
		defer wg.Done()
		fmt.Println("one")
	}()

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() {
		defer wg.Done()

		fmt.Println("two")
	}()

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	// The third one.
	go func() {
		defer wg.Done()
		// It says more.
		fmt.Println("three")
	}()

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)

	go func() { defer wg.Done(); fmt.Println("four") }()

	// want `use s.wg.Go, which calls s.wg.Add and s.wg.Done itself`
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer fmt.Println("five")

		for _, name := range all {
			if name == "" {
				return
			}
		}
	}()

	for _, name := range all {
		// want `use s.group.Go, which calls s.group.Add and s.group.Done itself`
		s.group.Add(1)
		go func() {
			defer s.group.Done()
			fmt.Println(name)
		}()
	}

	wg.Wait()
}

func last(wg *sync.WaitGroup, s *server) {
	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() {
		fmt.Println("one")
		wg.Done()
	}()

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() { fmt.Println("two"); wg.Done() }()

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() {
		fmt.Println("three") // the last one
		wg.Done()
	}()
}

// Several at once.

func pair(wg *sync.WaitGroup, s *server) {
	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(2)
	go func() {
		defer wg.Done()
		fmt.Println("one")
	}()
	go func() {
		fmt.Println("two")
		wg.Done()
	}()
	fmt.Println("both")
}

func loops(wg *sync.WaitGroup, s *server, n int) {
	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(len(s.jobs))
	for _, job := range s.jobs {
		go func() {
			defer wg.Done()
			job()
		}()
	}

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(n)
	for range n {
		go func() {
			defer wg.Done()
			fmt.Println("again")
		}()
	}

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(10)
	for i := 0; i < 10; i++ {
		go func() {
			defer wg.Done()
			fmt.Println(i)
		}()
	}
}

func nested(wg *sync.WaitGroup) {
	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() {
		defer wg.Done()

		var inner sync.WaitGroup
		// want `use inner.Go, which calls inner.Add and inner.Done itself`
		inner.Add(1)
		go func() {
			defer inner.Done()
			fmt.Println("inner")
		}()

		inner.Wait()
	}()
}

func blocks(wg *sync.WaitGroup, s *server, kind int) {
	switch kind {
	case 1:
		// want `use wg.Go, which calls wg.Add and wg.Done itself`
		wg.Add(1)
		go func() {
			defer wg.Done()
			fmt.Println("one")
		}()
	}

	select {
	case <-s.done:
		// want `use wg.Go, which calls wg.Add and wg.Done itself`
		wg.Add(1)
		go func() {
			defer wg.Done()
			fmt.Println("two")
		}()
	default:
	}
}

// Where a comment would get lost.

func comments(wg *sync.WaitGroup) {
	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() {
		defer wg.Done() // for the caller
		fmt.Println("one")
	}()

	// want `use wg.Go, which calls wg.Add and wg.Done itself`
	wg.Add(1)
	go func() {
		fmt.Println("two")
		// It is over.
		wg.Done()
	}()
}
