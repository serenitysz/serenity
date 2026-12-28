package sample

import "sync"

func received() (data []byte, err error) {
	done := make(chan struct{})

	go func() {
		defer close(done)

		data, err = fetch()
	}()

	<-done

	return data, err
}

func waited() (data []byte, err error) {
	var wg sync.WaitGroup

	wg.Add(1)

	go func() {
		defer wg.Done()

		data, err = fetch()
	}()

	wg.Wait()

	return data, err
}

func waitedLater() (err error) {
	var wg sync.WaitGroup
	defer wg.Wait()

	go func() {
		_, err = fetch()
	}()

	return err
}

func selected(done chan struct{}) (err error) {
	go func() {
		_, err = fetch()
	}()

	select {
	case <-done:
	}

	return err
}

// Nothing writes to it once the goroutine is there.
func started() (ch chan int) {
	ch = make(chan int)

	go func() {
		ch <- 1
	}()

	return ch
}

// These have a variable of their own.
func own() (data []byte, err error) {
	go func() {
		data, err := fetch()
		println(data, err)
	}()

	go func(err error) {
		println(err)
	}(err)

	go func() {
		for _, err := range []error{nil} {
			println(err)
		}
	}()

	return nil, nil
}

type answer struct{ err error }

func fields() (err error) {
	go func() {
		a := answer{err: nil}
		println(a.err)
	}()

	return nil
}

func unnamed() ([]byte, error) {
	var data []byte

	go func() {
		data, _ = fetch()
	}()

	return data, nil
}

func named() (err error) {
	go println(err)

	return nil
}

// A loop over a channel ends when somebody closes it.
func closed(n int) (err error) {
	done, all := make(chan int), results()

	go func() {
		defer close(done)

		_, err = fetch()
	}()

	switch n {
	case 0:
		for range done {
		}
	case 1:
		for n := range done {
			println(n)
		}
	default:
		for range all.done {
		}
	}

	return err
}

func forever() (err error) {
	go func() {
		_, err = fetch()
	}()

	select {}
}

func helper(done chan int) (err error) {
	go func() {
		_, err = fetch()
		close(done)
	}()

	waitFor(done)

	return err
}

// Nothing is called _.
func blank() (_ []byte, err error) {
	go func() {
		_, _ = fetch()
	}()

	return nil, nil
}
