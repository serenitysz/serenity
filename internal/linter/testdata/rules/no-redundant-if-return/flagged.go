package sample

import (
	"errors"
	"os"
)

var errEmpty = errors.New("empty")

func check(name string) error {
	if name == "" {
		return errEmpty
	}

	return nil
}

func one(name string) error {
	if err := check(name); err != nil {
		return err
	}

	return nil
}

func named(name string) (err error) {
	if e := check(name); nil != e {
		return e
	}
	return nil
}

type file struct {
	name string
	err  error
}

func (f *file) close() error {
	println(f.name)

	if err := f.err; err != nil {
		return err
	}

	return nil
}

func nested(name string, v any, list []string) error {
	closing := func() error {
		if err := check(name); err != nil {
			return err
		}

		return nil
	}

	defer closing()

	switch {
	case name == "a":
		if err := check("b"); err != nil {
			return err
		}

		return nil
	case name == "b":
		if err := v.(error); err != nil {
			return err
		}

		return nil
	}

	for _, s := range list {
		if s != "" {
			if err := check(
				s,
			); err != nil {
				return err
			}

			return nil
		}
	}

	// An if with more in it is no step like the last one.
	if err := check(name); err != nil {
		println(err)
		return err
	}

	if err := (check(name)); err != nil {
		return err
	}

	return nil
}

// The type of the result is not known in the ones below, so their fixes need a look.
func remove(name string) error {
	if err := os.Remove(name); err != nil {
		return err
	}

	return nil
}

type box[T any] struct{ value T }

func (b box[T]) check(visit func(T) error) error {
	if err := visit(b.value); err != nil {
		return err
	}

	return nil
}

func (b *box[T]) both(visit func(T) error) error {
	if b != nil {
		if err := b.check(visit); err != nil {
			return err
		}

		return nil
	}

	if err := func() error { return errEmpty }(); err != nil {
		return err
	}

	return nil
}

// want 19 `the error of check is nil when nothing went wrong, so return it without this if`
// want 27 `the error of check is nil when nothing went wrong, so return it without this if`
// want 41 `the error is nil when nothing went wrong, so return it without this if`
// want 50 `the error of check is nil when nothing went wrong, so return it without this if`
// want 61 `the error of check is nil when nothing went wrong, so return it without this if`
// want 67 `the error is nil when nothing went wrong, so return it without this if`
// want 76 `the error of check is nil when nothing went wrong, so return it without this if`
// want 92 `the error is nil when nothing went wrong, so return it without this if`
// want 101 `the error of os.Remove is nil when nothing went wrong, so return it without this if`
// want 111 `the error of visit is nil when nothing went wrong, so return it without this if`
// want 120 `the error of b.check is nil when nothing went wrong, so return it without this if`
// want 127 `the error is nil when nothing went wrong, so return it without this if`
