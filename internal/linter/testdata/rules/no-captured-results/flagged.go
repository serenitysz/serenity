package sample

import (
	"context"
	"time"
)

func fetch() ([]byte, error) { return nil, nil }

func load() (data []byte, err error) {
	go func() {
		data, err = fetch() // want `the goroutine uses the result "data" of a function that can return before it ends; give it a variable of its own` `the goroutine uses the result "err" of a function that can return before it ends; give it a variable of its own`
	}()

	return data, err
}

// The return writes to n while the goroutine reads it.
func count() (n int) {
	go func() {
		println(n) // want `the goroutine uses the result "n" of a function that can return before it ends; give it a variable of its own`
	}()

	return 1
}

func bare() (err error) {
	go func() {
		println(err) // want `the goroutine uses the result "err" of a function that can return before it ends; give it a variable of its own`
	}()

	_, err = fetch()

	return
}

// The other case ends the function first.
func timeout(ctx context.Context) (data []byte, err error) {
	done := make(chan struct{})

	go func() {
		defer close(done)

		data, err = fetch() // want `the goroutine uses the result "data" of a function that can return before it ends; give it a variable of its own` `the goroutine uses the result "err" of a function that can return before it ends; give it a variable of its own`
	}()

	select {
	case <-done:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Second):
	}

	return data, err
}

var literal = func() (n int) {
	go func() {
		n++ // want `the goroutine uses the result "n" of a function that can return before it ends; give it a variable of its own`
	}()

	return n
}

func nested() (err error) {
	go func() {
		go func() {
			_, err = fetch() // want `the goroutine uses the result "err" of a function that can return before it ends; give it a variable of its own`
		}()
	}()

	return err
}
