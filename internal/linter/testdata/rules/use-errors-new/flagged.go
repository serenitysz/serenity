package sample

import (
	"errors"
	"fmt"
)

var errNoUser = fmt.Errorf("no user") // want `use errors.New instead of fmt.Errorf: the message has nothing to format`

var errAll = errors.Join(fmt.Errorf("a"), fmt.Errorf(`b`)) // want `use errors.New instead of fmt.Errorf: the message has nothing to format` `use errors.New instead of fmt.Errorf: the message has nothing to format`

func check(id int) error {
	if id == 0 {
		return fmt.Errorf("") // want `use errors.New instead of fmt.Errorf: the message has nothing to format`
	}

	if id < 0 {
		// want `use errors.New instead of fmt.Errorf: the message has nothing to format`
		return fmt.Errorf( // the first try
			"a number below zero " +
				"does not work", // so far
		)
	}

	if id > 9 {
		return fmt.Errorf(("too large")) // want `use errors.New instead of fmt.Errorf: the message has nothing to format`
	}

	errors := fmt.Errorf("a \"quoted\"\ttext") // want `use errors.New instead of fmt.Errorf: the message has nothing to format`
	inner := fmt.Errorf("no name is free")     // want `use errors.New instead of fmt.Errorf: the message has nothing to format`

	return fmt.Errorf("%w, %w", errors, inner)
}
