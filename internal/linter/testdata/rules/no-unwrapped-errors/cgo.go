package sample

// #include <stdio.h>
import "C" // cgo

// The added import goes between the comment above and this one.
func cgo(run func() error) error {
	if err := run(); err != nil {
		return err // want `error value "err" in function "cgo" should be wrapped before it is returned`
	}

	return run()
}
