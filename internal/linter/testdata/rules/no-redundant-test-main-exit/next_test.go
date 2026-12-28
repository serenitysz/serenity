package sample_test

import (
	"os"
	tests "testing"
)

func TestMain(mm *tests.M) {
	var status = mm.Run()

	os.Exit(status) // want `remove os.Exit: the test program exits with the result of m.Run by itself`
}
