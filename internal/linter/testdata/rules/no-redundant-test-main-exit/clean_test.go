package sample

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	code := m.Run()
	if code == 0 && isLeaking() {
		fmt.Println("some goroutines still run")
		code = 1
	}

	os.Exit(code)
}

func isLeaking() bool { return false }

type suite struct{}

func (suite) TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func run(m *testing.M) {
	os.Exit(m.Run())
}
