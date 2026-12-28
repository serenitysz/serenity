package sample

import (
	"log"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

func Example() {
	log.Fatal("no")
}

func Example_two() {
	log.Fatal("no")
}

func Examples() {
	log.Fatal("no") // want `only main and init should call log.Fatal, which can end the program; return an error`
}

func ExampleLoad(name string) {
	log.Fatal(name) // want `only main and init should call log.Fatal, which can end the program; return an error`
}
