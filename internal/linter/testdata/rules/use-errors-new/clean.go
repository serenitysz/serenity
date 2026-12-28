package sample

import (
	"errors"
	"fmt"
)

const message = "no user"

func fine(id int, args ...any) error {
	switch id {
	case 0:
		return errors.New("no user")
	case 1:
		return fmt.Errorf("no user %d", id)
	case 2:
		return fmt.Errorf("%w", errors.ErrUnsupported)
	case 3:
		return fmt.Errorf("no user", args...)
	case 4:
		return fmt.Errorf("100%% wrong")
	case 5:
		return fmt.Errorf("a verb in \x25d")
	case 6:
		return fmt.Errorf(message)
	case 7:
		return fmt.Errorf("no user " + message)
	case 8:
		return fmt.Errorf(fmt.Sprint("no user"))
	}

	return nil
}

type fake struct{}

func (fake) Errorf(text string) error { return nil }

func shadowed(fmt fake) error { return fmt.Errorf("no user") }

func other(f fake) error { return f.Errorf("no user") }
