package sample

import (
	problems "errors"
	text "fmt"
)

var errOther = problems.New("other")

func renamed(problem int) error {
	return text.Errorf("renamed") // want `use errors.New instead of text.Errorf: the message has nothing to format`
}

func hidden(problems int) error {
	return text.Errorf("no way to say errors here") // want `use errors.New instead of text.Errorf: the message has nothing to format`
}
