package sample

import (
	"flag"
	"log"
	"os"
	"syscall"
)

func load(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err) // want `only main and init should call log.Fatal, which can end the program; return an error`
	}

	if len(data) == 0 {
		log.Panicf("%s is empty", path) // want `only main and init should call log.Panicf, which can end the program; return an error`
	}

	return data
}

type command struct{}

func (command) main() {
	flag.Parse() // want `only main and init should call flag.Parse, which ends the program when a flag is wrong; use flag.ContinueOnError`
	os.Exit(1)   // want `only main and init should call os.Exit, which can end the program; return an error`
}

func main() {
	syscall.Exit(1) // want `only main and init should call syscall.Exit, which can end the program; return an error`
}

func flags() *flag.FlagSet {
	return flag.NewFlagSet("sample", flag.ExitOnError) // want `only main and init should call flag.NewFlagSet, which ends the program when a flag is wrong; use flag.ContinueOnError`
}

var fail = func() {
	os.Exit(1) // want `only main and init should call os.Exit, which can end the program; return an error`
}

func TestMain() {
	os.Exit(1) // want `only main and init should call os.Exit, which can end the program; return an error`
}
