package sample

import (
	"os"
)

// The wants sit above the returns: the fix moves a comment after the return into the call.
func guarded(path string) error {
	if err := os.Remove(path); err != nil {
		// want `error value "err" in function "guarded" should be wrapped before it is returned`
		return err
	}

	return nil
}

func reversed(path string) (cause error) {
	cause = os.Remove(path)
	if nil != cause {
		path += "~"

		// want `error value "cause" in function "reversed" should be wrapped before it is returned`
		return cause
	}

	return nil
}

// fmt.Errorf("%w", nil) is not nil, so there is no fix where the error may be nil.
func unguarded(path string) error {
	err := os.Remove(path)

	// want `error value "err" in function "unguarded" should be wrapped before it is returned`
	return err
}

func reassigned(path string) error {
	err := os.Remove(path)
	if err != nil {
		err = os.Remove(path + "~")

		// want `error value "err" in function "reassigned" should be wrapped before it is returned`
		return err
	}

	return nil
}

func closure(path string) (func() error, error) {
	err := os.Remove(path)

	return func() error {
		if err != nil {
			// want `error value "err" in function "anonymous function" should be wrapped before it is returned`
			return err
		}

		return nil
	}, nil
}
