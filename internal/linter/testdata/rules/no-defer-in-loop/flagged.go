package sample

import "os"

func remove(paths []string) {
	for _, path := range paths {
		defer os.Remove(path) // want `avoid defer inside loops in function "remove"`
	}

	for i := 0; i < len(paths); i++ {
		if paths[i] != "" {
			func() { _ = paths[i] }()

			defer os.Remove(paths[i]) // want `avoid defer inside loops in function "remove"`
		}
	}

	go func() {
		for {
			defer os.Remove("") // want `avoid defer inside loops in function "anonymous function"`
		}
	}()
}
