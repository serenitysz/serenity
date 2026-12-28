package sample

import "errors"

import "fmt"

func alone(id int) error {
	return errors.New(fmt.Sprintf("no user %d", id)) // want `use fmt.Errorf(...) instead of errors.New(fmt.Sprintf(...))`
}
