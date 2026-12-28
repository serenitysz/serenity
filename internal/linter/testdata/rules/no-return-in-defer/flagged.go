package sample

import (
	"errors"
	"os"
)

func save(f *os.File) error {
	defer func() error {
		return f.Close() // want `nothing gets what a deferred function returns; give it to a named result of the function around`
	}()

	return nil
}

func more(ok bool) {
	defer func() (int, error) {
		if ok {
			return 1, nil // want `nothing gets what a deferred function returns; give it to a named result of the function around`
		}

		return 0, errors.New("no") // want `nothing gets what a deferred function returns; give it to a named result of the function around`
	}()
}
