package sample

import "os"

func closeAll(files []*os.File) {
	defer os.Remove("lock")

	for _, file := range files {
		// Runs at the end of each iteration.
		func() {
			defer file.Close()
		}()
	}

	defer os.Remove("log")
}
