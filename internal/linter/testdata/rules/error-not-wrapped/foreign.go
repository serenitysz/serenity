package sample

import (
	"errors"
	"os"
)

func maybeMade(path string) error {
	err := os.Remove(path)
	if path == "" {
		err = errors.New("empty path")
	}

	return err // want `error value "err" in function "maybeMade" should be wrapped before it is returned`
}

func fromBranch(path string) error {
	var err error
	if path != "" {
		err = os.Remove(path)
	}

	return err // want `error value "err" in function "fromBranch" should be wrapped before it is returned`
}

func fromLoop(paths []string) error {
	var err error

	for _, path := range paths {
		if err != nil {
			// want `error value "err" in function "fromLoop" should be wrapped before it is returned`
			return err
		}

		err = os.Remove(path)
	}

	return nil
}

func fromParam(err error) error {
	return err // want `error value "err" in function "fromParam" should be wrapped before it is returned`
}

func fromRange(errs []error) error {
	for _, err := range errs {
		return err // want `error value "err" in function "fromRange" should be wrapped before it is returned`
	}

	return nil
}

func fromChannel(results chan error, stop chan struct{}) error {
	select {
	case err := <-results:
		return err // want `error value "err" in function "fromChannel" should be wrapped before it is returned`
	case <-stop:
		return nil
	}
}

func fromPointer(read func(*error)) error {
	var err error
	read(&err)

	return err // want `error value "err" in function "fromPointer" should be wrapped before it is returned`
}

func fromClosure(path string) func() error {
	var err error
	get := func() error {
		return err // want `error value "err" in function "anonymous function" should be wrapped before it is returned`
	}

	err = os.Remove(path)

	return get
}

func fromSwitch(err error) error {
	switch typed := err.(type) {
	case nil:
		return nil
	default:
		return typed // want `error value "typed" in function "fromSwitch" should be wrapped before it is returned`
	}
}

func fromCopy(path string) error {
	cause := os.Remove(path)
	err := cause

	return err // want `error value "err" in function "fromCopy" should be wrapped before it is returned`
}
