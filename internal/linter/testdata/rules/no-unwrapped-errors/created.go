package sample

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

type pathErrors []error

func (pathErrors) Error() string { return "some paths failed" }

type closedError struct{}

func (*closedError) Error() string { return "closed" }

var closed error = &closedError{}

// Nothing is lost by returning an error made in this function, or one already wrapped.
func made(paths []string) error {
	err := errors.New("no paths")
	if len(paths) == 0 {
		return err
	}

	joined := errors.Join(os.Remove(paths[0]), os.Remove(paths[1]))

	return joined
}

func wrapped(path string) error {
	err := os.Remove(path)
	if err != nil {
		err = fmt.Errorf("remove %s: %w", path, err)
		return err
	}

	if err := os.Remove(path); err != nil {
		cause := fmt.Errorf("remove again: %w", err)
		return cause
	}

	return nil
}

// After the if, the error is nil or wrapped.
func wrappedBefore(path string) (err error) {
	err = os.Remove(path)
	if err != nil {
		err = fmt.Errorf("remove: %w", err)
	}

	return err
}

func literal() error {
	err := &closedError{}
	return err
}

func onePathAtATime(paths []string) error {
	var err error

	for _, path := range paths {
		if path == "" {
			err = errors.New("empty path")
		}
	}

	return err
}

func collected(paths []string) error {
	var errs pathErrors

	for _, path := range paths {
		errs = append(errs, os.Remove(path))
	}

	return errs
}

// Sentinels: callers compare with them.
func sentinels(done bool) error {
	if done {
		return closed
	}

	err := io.EOF

	return err
}

func dereferenced(e closedError) error {
	c := &e
	return c
}

// These have a type of their own.
func picked(err error, path string) error {
	if closedErr, ok := err.(*closedError); ok {
		return closedErr
	}

	if closedErr, ok := errors.AsType[*closedError](err); ok {
		return closedErr
	}

	switch typed := err.(type) {
	case *closedError:
		return typed
	}

	failed := make(pathErrors, 0)
	if path == "" {
		return failed
	}

	_, _, errno := syscall.Syscall(syscall.SYS_FSYNC, 0, 0, 0)
	if errno != 0 {
		return errno
	}

	_, _, code := syscall.Syscall(syscall.SYS_FSYNC, 0, 0, 0)
	if code == 0 {
		return nil
	}

	return code
}

func wrappedUnlessTyped(path string) error {
	err := os.Remove(path)
	if err != nil {
		if _, ok := err.(*closedError); !ok {
			err = fmt.Errorf("remove: %w", err)
		}
	}

	return err
}

func renamed(path string) error {
	cause := fmt.Errorf("no path %q", path)
	err := cause

	return err
}
