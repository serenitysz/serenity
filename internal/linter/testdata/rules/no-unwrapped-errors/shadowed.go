package sample

import "os"

// The fix cannot call fmt.Errorf where another fmt is declared.
func shadowed(fmt string) error {
	if err := os.Remove(fmt); err != nil {
		return err // want `error value "err" in function "shadowed" should be wrapped before it is returned`
	}

	return nil
}
