package sample

import (
	"errors"
	text "fmt"
)

var errOther = errors.New("other")

func other(id int) error {
	// want `use text.Errorf(...) instead of errors.New(fmt.Sprintf(...))`
	return errors.New(text.Sprintf("no user %d", id))
}
