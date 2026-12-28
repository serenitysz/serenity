package sample

import (
	"errors"
	"fmt"
	"os"
)

// ErrClosed has no function around it.
var ErrClosed = errors.New("Connection is closed") // want `error message "Connection is closed" should start with a lowercase letter`

var byCode = map[int]error{
	404: errors.New("not found."), // want `error message "not found." should not end with punctuation or a newline`
}

// An error is not only made where a function returns it.
func places(results chan<- error, report func(error)) (err error) {
	defer func() {
		err = errors.Join(err, errors.New("Closing failed")) // want `error message "Closing failed" in function "anonymous function" should start with a lowercase letter`
	}()

	first := errors.New("An error occurred!") // want `error message "An error occurred!" in function "places" should start with a lowercase letter and should not end with punctuation or a newline`
	results <- fmt.Errorf("Sent %w", first)   // want `error message "Sent %w" in function "places" should start with a lowercase letter`
	report(errors.New("done:"))               // want `error message "done:" in function "places" should not end with punctuation or a newline`

	if first != nil {
		panic(fmt.Errorf("A state that %q has no name for", os.Args)) // want `error message "A state that %q has no name for" in function "places" should start with a lowercase letter`
	}

	return fmt.Errorf("Outside: %w", fmt.Errorf("Inside: %w", first)) // want `error message "Outside: %w" in function "places" should start with a lowercase letter` `error message "Inside: %w" in function "places" should start with a lowercase letter`
}

// Any type of error has a method called Error, so this is a word like others.
type failure struct{ err error }

func (f failure) Error() string { return f.err.Error() }

func parse() error {
	return failure{errors.New("Error while parsing the flags")} // want `error message "Error while parsing the flags" in function "parse" should start with a lowercase letter`
}
