package sample

import (
	"fmt"
	"os"
	"strconv"
)

func fine(name string) error {
	return check(name)
}

func wrapped(name string) error {
	if err := check(name); err != nil {
		return fmt.Errorf("check %s: %w", name, err)
	}

	return nil
}

// The last step looks like the ones before it, and a new one can come after it.
func steps(name string) error {
	if err := check(name); err != nil {
		return err
	}

	if err := check(name + "!"); err != nil {
		return err
	}

	return nil
}

func values(name string) error {
	if _, err := strconv.Atoi(name); err != nil {
		return err
	}

	if err := check(name); err != nil {
		return err
	}

	return nil
}

func two(name string) error {
	if _, err := os.Stat(name); err != nil {
		return err
	}

	return nil
}

func results(name string) (int, error) {
	if err := check(name); err != nil {
		return 0, err
	}

	return 1, nil
}

type problem struct{ text string }

func (p *problem) Error() string { return p.text }

func find(name string) *problem {
	if name == "" {
		return &problem{"empty"}
	}

	return nil
}

// Returning the pointer as it is would give an error that is never nil.
func pointer(name string) error {
	if err := find(name); err != nil {
		return err
	}

	return nil
}

func pointers(list map[string]*problem, name string) error {
	if err := list[name]; err != nil {
		return err
	}

	return nil
}

func same(name string) *problem {
	if err := find(name); err != nil {
		return err
	}

	return nil
}

// A deferred function may look at the variable.
func deferred(name string) (err error) {
	defer func() { println(err) }()

	if err = check(name); err != nil {
		return err
	}

	return nil
}

func comments(name string) error {
	// This one is about the call.
	if err := check(name); err != nil {
		// Without a name, there is nothing to do.
		return err
	}

	return nil
}

func behind(name string) error {
	if err := check(name); err != nil {
		return err
	}

	return nil // The name is fine.
}

func others(name string, err error) error {
	if name == "a" {
		if e := check(name); e != nil {
			return err
		}

		return nil
	}

	if name == "b" {
		if err := check(name); err == nil {
			return err
		}

		return nil
	}

	if name == "c" {
		if err := check(name); err != nil && name != "" {
			return err
		}

		return nil
	}

	if name == "d" {
		if err := check(name); err != nil {
			return err
		} else {
			println("fine")
		}

		return nil
	}

	if name == "e" {
		if err := check(name); err != nil {
			return err
		}

		println("fine")

		return nil
	}

	if err := check(name); err != nil {
		return err
	}

	return errEmpty
}

func last(name string) error {
	if name != "" {
		if err := check(name); err != nil {
			return err
		}
	}

	return nil
}

func apart(name string) error {
	err := check(name)
	if err != nil {
		return err
	}

	return nil
}
