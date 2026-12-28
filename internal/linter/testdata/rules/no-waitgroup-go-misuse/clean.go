package sample

import "sync"

type group struct{}

func (group) Go(f func()) { f() }

func (group) Done() {}

func right(wg *sync.WaitGroup, other *sync.WaitGroup, g group, job func()) {
	wg.Go(job)

	wg.Go(func() {
		defer other.Done()

		job()
	})

	wg.Go(func() {
		defer func() {
			if cause := recover(); cause != nil {
				println("failed")
			}
		}()

		panic("a job")
	})

	wg.Go(func() {
		go func() {
			defer wg.Done()
		}()
	})

	g.Go(func() {
		defer g.Done()

		panic("this one can")
	})

	go func() {
		defer wg.Done()

		job()
	}()
}
