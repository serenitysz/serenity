package sample

import (
	"errors"
	"fmt"
	"os"
)

var ErrMissing = errors.New("missing")

var errClosed = errors.New("closed")

func wrapped(path string) error {
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}

	return nil
}

// Callers compare sentinels, so there is nothing to wrap.
func sentinels(open bool) error {
	if open {
		return ErrMissing
	}

	return errClosed
}

func direct(path string) error { return os.Remove(path) }

// Only a function whose single result is an error is checked.
func read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return data, nil
}

func count(n int) int { return n }

func bare() (err error) {
	return
}
