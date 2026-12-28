package sample

import (
	"errors"
	"fmt"
	"testing"
)

type log struct{}

func (log) Error(args ...any) {}

func fine(t *testing.T, l log, id int) error {
	t.Error("got", fmt.Sprintf("%d", id))
	t.Errorf("got %d", id)
	t.Log(fmt.Sprint(id))
	t.Log(fmt.Sprintln(id))
	l.Error(fmt.Sprintf("got %d", id))

	if id == 0 {
		return errors.New("no user")
	}

	return fmt.Errorf("no user %d", id)
}

type fake struct{}

func (fake) New(text string) error { return nil }

func shadowed(errors fake) error { return errors.New(fmt.Sprintf("%d", 1)) }
