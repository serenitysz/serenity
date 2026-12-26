package sample

import "os"

// These run once: nothing after the defer starts another iteration.
func first(paths []string) error {
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		defer file.Close()

		return file.Sync()
	}

	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		defer file.Close()

		if err := file.Sync(); err != nil {
			return err
		}

		break
	}

	for {
		if len(paths) > 0 {
			if paths[0] != "" {
				defer os.Remove(paths[0])
			}
			paths = nil
		}

		panic("no paths")
	}
}
