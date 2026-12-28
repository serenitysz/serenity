package sample

import "os"

func named(f *os.File) (err error) {
	defer func() {
		if err != nil {
			return
		}

		err = f.Close()
	}()

	defer f.Close()

	defer func() (err error) {
		return
	}()

	defer func() {
		each(func() bool {
			return true
		})
	}()

	func() error {
		return nil
	}()

	return nil
}

func each(func() bool) {}
