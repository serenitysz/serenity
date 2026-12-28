package sample

import (
	"errors" // the usual ones
	"fmt"
)

func commented(id int) error {
	return errors.New(fmt.Sprintf("no user %d", id)) // want `use fmt.Errorf(...) instead of errors.New(fmt.Sprintf(...))`
}
