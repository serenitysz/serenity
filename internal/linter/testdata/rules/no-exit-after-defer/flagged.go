package sample

import (
	"log"
	"os"
	"syscall"
)

func main() {
	f, err := os.Create("report.txt")
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	if _, err := f.WriteString("report"); err != nil {
		log.Fatal(err) // want `log.Fatal ends the program, so what line 14 defers does not run`
	}

	os.Exit(0) // want `os.Exit ends the program, so what line 14 defers does not run`
}

func nested(ok bool) {
	if ok {
		defer println("done")
	}

	for range 3 {
		syscall.Exit(1) // want `syscall.Exit ends the program, so what line 25 defers does not run`
	}
}

var literal = func() {
	defer func() {
		println("done")
	}()

	log.Fatalf("no %d", 1) // want `log.Fatalf ends the program, so what line 34 defers does not run`
}
