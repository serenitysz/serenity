package sample

import (
	"errors"
	"testing"
)

// Only the author of a test reads its messages.
func TestMessages(t *testing.T) {
	err := errors.New("An error.")
	if messages("", 0) == err {
		t.Fatal(errors.New("Same."))
	}
}
