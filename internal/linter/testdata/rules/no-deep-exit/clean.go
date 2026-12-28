package sample

import (
	"errors"
	"flag"
	"log"
	"os"
	"testing"
)

func init() {
	if len(os.Args) > 9 {
		log.Fatal("too many")
	}
}

var set = flag.NewFlagSet("sample", flag.ContinueOnError)

func read(t *testing.T, args []string) error {
	set.Parse(args)
	t.Fatal("this ends the test only")

	if len(args) == 0 {
		panic("a mistake of the program")
	}

	return errors.New("no")
}

type exiter struct{}

func (exiter) Exit(int) {}

func shadowed(os exiter) {
	os.Exit(1)
}
