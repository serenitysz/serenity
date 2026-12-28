package sample

import (
	"fmt"

	"github.com/pkg/errors"
)

// The functions of the packages called errors that wrap one take the message after it.
func wrapped(err error, id int) error {
	switch id {
	case 0:
		return errors.Wrap(err, "Reading failed") // want `error message "Reading failed" in function "wrapped" should start with a lowercase letter`
	case 1:
		return errors.Wrapf(err, "reading %d.", id) // want `error message "reading %d." in function "wrapped" should not end with punctuation or a newline`
	case 2:
		return errors.WithMessage(err, "Reading failed!") // want `error message "Reading failed!" in function "wrapped" should start with a lowercase letter and should not end with punctuation or a newline`
	case 3:
		return errors.WithMessagef(err, "Reading %d", id) // want `error message "Reading %d" in function "wrapped" should start with a lowercase letter`
	case 4:
		return errors.Errorf("Reading %d", id) // want `error message "Reading %d" in function "wrapped" should start with a lowercase letter`
	case 5:
		return errors.Wrapf(err, "reading %s", "Dr. Who.")
	case 6:
		return errors.WithStack(fmt.Errorf("reading %d", id))
	}

	return errors.Wrap(errors.New("A first problem"), "Then this one") // want `error message "A first problem" in function "wrapped" should start with a lowercase letter` `error message "Then this one" in function "wrapped" should start with a lowercase letter`
}
