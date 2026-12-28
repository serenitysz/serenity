package sample

import (
	"errors"
	"fmt"
)

func capitalized() error {
	return errors.New("Missing name") // want `error message "Missing name" in function "capitalized" should start with a lowercase letter`
}

func punctuated(err error) error {
	return fmt.Errorf("read config: %w.", err) // want `error message "read config: %w." in function "punctuated" should not end with punctuation or a newline`
}

func both(name string) (int, error) {
	return 0, fmt.Errorf("Unknown user %q!!", name) // want `error message "Unknown user %q!!" in function "both" should start with a lowercase letter and should not end with punctuation or a newline`
}

// The fix keeps the quotes and escapes as written.
func quotes(raw bool) error {
	if raw {
		return errors.New(`Raw "text":`) // want "error message \"Raw \\\"text\\\":\" in function \"quotes\" should start with a lowercase letter and should not end with punctuation or a newline"
	}

	return errors.New("Ação\tfalhou;") // want "error message \"Ação\\tfalhou;\" in function \"quotes\" should start with a lowercase letter and should not end with punctuation or a newline"
}

// Nothing would be left of these messages, or the capital is not written as a letter.
func unfixable(escaped bool) error {
	if escaped {
		return errors.New("\x41 name is missing") // want `error message "A name is missing" in function "unfixable" should start with a lowercase letter`
	}

	return errors.New("...") // want `error message "..." in function "unfixable" should not end with punctuation or a newline`
}

func article(kind int) error {
	switch kind {
	case 0:
		return errors.New("A name is missing") // want `error message "A name is missing" in function "article" should start with a lowercase letter`
	case 1:
		return errors.New("An API key is missing") // want `error message "An API key is missing" in function "article" should start with a lowercase letter`
	}

	return errors.New("The API key is missing") // want `error message "The API key is missing" in function "article" should start with a lowercase letter`
}

// The dots after a first word are not part of it, as that of os.Open is.
func dots(kind int) error {
	switch kind {
	case 0:
		return errors.New("Done.") // want `error message "Done." in function "dots" should start with a lowercase letter and should not end with punctuation or a newline`
	case 1:
		return errors.New("Loading...") // want `error message "Loading..." in function "dots" should start with a lowercase letter`
	case 2:
		return errors.New("No. 5 failed") // want `error message "No. 5 failed" in function "dots" should start with a lowercase letter`
	case 3:
		return errors.New("Node.js...")
	}

	return errors.New("U.S.: not a code") // the last dot is that of a name
}
