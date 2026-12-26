package sample

import "os"

// Each of these may start another iteration after the defer.
func again(paths []string, retry bool) error {
	for _, path := range paths {
		defer os.Remove(path) // want `avoid defer inside loops in function "again"`

		if retry {
			continue
		}

		return nil
	}

	for _, path := range paths {
		for range 2 {
			defer os.Remove(path) // want `avoid defer inside loops in function "again"`

			break
		}
	}

	for _, path := range paths {
		switch path {
		case "":
			defer os.Remove(path) // want `avoid defer inside loops in function "again"`

			break
		}
	}

next:
	for _, path := range paths {
		for {
			defer os.Remove(path) // want `avoid defer inside loops in function "again"`

			continue next
		}
	}

	return nil
}
