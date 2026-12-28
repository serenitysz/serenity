package sample

import "errors"

func newlines(kind int) error {
	switch kind {
	case 0:
		return errors.New("newlines are fun\n") // want `error message "newlines are fun\n" in function "newlines" should not end with punctuation or a newline`
	case 1:
		return errors.New("Newlines are really fun. \n\n") // want `error message "Newlines are really fun. \n\n" in function "newlines" should start with a lowercase letter and should not end with punctuation or a newline`
	case 2:
		return errors.New("one\nin the middle")
	case 3:
		return errors.New("tried it all...\n") // want `error message "tried it all...\n" in function "newlines" should not end with punctuation or a newline`
	case 4:
		return errors.New("expected :\n") // want `error message "expected :\n" in function "newlines" should not end with punctuation or a newline`
	case 5:
		return errors.New("cannot start: \n") // want `error message "cannot start: \n" in function "newlines" should not end with punctuation or a newline`
	case 6:
		return errors.New("done. \n \n") // want `error message "done. \n \n" in function "newlines" should not end with punctuation or a newline`
	}

	// want `error message "usage: tool [flags]\n\nflags:\n  -v\n" in function "newlines" should not end with punctuation or a newline`
	return errors.New(`usage: tool [flags]

flags:
  -v
`)
}

// An escape sequence stands for the end of these, or nothing would be left of them.
func escaped(kind int) error {
	switch kind {
	case 0:
		return errors.New("done\x2e") // want `error message "done." in function "escaped" should not end with punctuation or a newline`
	case 1:
		return errors.New("done\x0a") // want `error message "done\n" in function "escaped" should not end with punctuation or a newline`
	}

	return errors.New("\n") // want `error message "\n" in function "escaped" should not end with punctuation or a newline`
}
