package sample

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if err := connect(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	os.Exit(m.Run()) // want `remove os.Exit: the test program exits with the result of m.Run by itself`
}

func connect() error { return nil }
