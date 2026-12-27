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
