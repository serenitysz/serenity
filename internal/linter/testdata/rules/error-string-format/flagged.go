package sample

import (
	"errors"
	"fmt"
)

func capitalized() error {
	return errors.New("Missing name") // want `error message "Missing name" in function "capitalized" should start with a lowercase letter`
}

func punctuated(err error) error {
	return fmt.Errorf("read config: %w.", err) // want `error message "read config: %w." in function "punctuated" should not end with punctuation`
}

func both(name string) (int, error) {
	return 0, fmt.Errorf("Unknown user %q?!", name) // want `error message "Unknown user %q?!" in function "both" should start with a lowercase letter and should not end with punctuation`
}

// The fix keeps the quotes and escapes as written.
func quotes(raw bool) error {
	if raw {
		return errors.New(`Raw "text":`) // want "error message \"Raw \\\"text\\\":\" in function \"quotes\" should start with a lowercase letter and should not end with punctuation"
	}

	return errors.New("Ação\tfalhou;") // want "error message \"Ação\\tfalhou;\" in function \"quotes\" should start with a lowercase letter and should not end with punctuation"
}

// Nothing would be left of these messages, or the capital is not written as a letter.
func unfixable(escaped bool) error {
	if escaped {
		return errors.New("\x41 name is missing") // want `error message "A name is missing" in function "unfixable" should start with a lowercase letter`
	}

	return errors.New("...") // want `error message "..." in function "unfixable" should not end with punctuation`
}

func article() error {
	return errors.New("A name is missing") // want `error message "A name is missing" in function "article" should start with a lowercase letter`
}
