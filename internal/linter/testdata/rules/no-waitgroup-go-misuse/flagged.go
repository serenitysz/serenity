package sample

import (
	"log"
	"sync"
)

type server struct {
	wg   sync.WaitGroup
	jobs []func() error
}

func (s *server) run() {
	for _, job := range s.jobs {
		s.wg.Go(func() {
			defer s.wg.Done() // want `s.wg.Go calls Done when the function ends, so this one is once too many`

			if err := job(); err != nil {
				panic(err) // want `a function given to s.wg.Go must not panic`
			}
		})
	}

	s.wg.Wait()
}

func others(wg *sync.WaitGroup) {
	wg.Go(func() {
		defer func() {
			println("done")
			wg.Done() // want `wg.Go calls Done when the function ends, so this one is once too many`
		}()

		log.Panicln("no") // want `a function given to wg.Go must not panic`
	})
}
