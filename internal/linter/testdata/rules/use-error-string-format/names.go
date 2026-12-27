package sample

import (
	"errors"
	"fmt"
)

// Token is declared in this file, Tree in another one.
type Token struct{}

func (Token) Write() error {
	return errors.New("Write after Close")
}

func names(in string) error {
	switch in {
	case "tree":
		return errors.New("Tree has no root")
	case "field":
		return fmt.Errorf("Version Negotiation packet %q is empty", in)
	case "question":
		return errors.New("unknown flag; did you mean --config?")
	case "language":
		return errors.New("Go is not installed")
	case "cut":
		return fmt.Errorf("string not terminated: %s...", in)
	case "cut2":
		return errors.New("string not terminated: …")
	}

	return nil
}
