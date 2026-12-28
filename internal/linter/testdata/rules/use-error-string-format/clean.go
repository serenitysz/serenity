package sample

import (
	"errors"
	"fmt"
)

// Parser is named in the messages below.
type Parser struct{}

func messages(name string, step int) error {
	switch step {
	case 0:
		return errors.New("name is missing")
	case 1:
		return errors.New("HTTP request failed")
	case 2:
		return errors.New("IPv6 is not supported")
	case 3:
		return errors.New("GitHub answered with an error")
	case 4:
		return errors.New("Read() failed")
	case 5:
		return errors.New("Parser: no input")
	case 6:
		return errors.New("I can't open the file")
	case 7:
		return errors.New("")
	case 8:
		return errors.New(name)
	}

	// Not an error constructor.
	fmt.Println("Done.")

	return nil
}

// These end with the signs that they are about, or with dots that say that something is left out.
var signs = []error{
	errors.New("values must be separated by ;"),
	errors.New("a name cannot have any of .!:;"),
	errors.New("the queries are select, insert..."),
	errors.New("did you mean --config?"),
}

// A first word with another capital letter, a digit or a dot has a case of its own.
var spelled = []error{
	errors.New("XML time"),
	errors.New("OTP should be ok"),
	errors.New("H264 should be ok"),
	errors.New("I/O should be ok"),
	errors.New("U.S. should be ok"),
	errors.New("Wi-Fi should be ok"),
	errors.New("Version Negotiation failed"),
}

type stack struct{ items []string }

func (s *stack) New(name string) {}

func (s *stack) Errorf(format string, args ...any) {}

// Only what the constructors of errors get is a message, and only when all of it is known.
func others(errs *stack, format, prefix string) error {
	errs.New("A name.")
	errs.Errorf("Done with %s.", prefix)

	if prefix != "" {
		return errors.New(prefix + "Name.")
	}

	return fmt.Errorf(format, "A name.")
}
