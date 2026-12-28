package sample

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit((m.Run())) // want `remove os.Exit: the test program exits with the result of m.Run by itself`
}
