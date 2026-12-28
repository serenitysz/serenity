package main

import (
	"flag"
	"os"
)

func main() {
	flag.Parse()

	defer func() {
		os.Exit(1)
	}()
}
