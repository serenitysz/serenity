package sample

import (
	"errors"
	"fmt"
	"net/http"
	"time"
)

type (
	server  struct{ port int }
	level   int
	stopper interface{ stop() }
)

var retries int = 0 // want `declaration of "retries" sets the zero value; drop "= 0"`

var (
	name    string        = ""                  // want `declaration of "name" sets the zero value; drop "= \"\""`
	raw     string        = ``                  // want "declaration of \"raw\" sets the zero value; drop \"= ``\""
	open    bool          = false               // want `declaration of "open" sets the zero value; drop "= false"`
	ratio   float64       = 0.0                 // want `declaration of "ratio" sets the zero value; drop "= 0.0"`
	last    error         = nil                 // want `declaration of "last" sets the zero value; drop "= nil"`
	current level         = 0                   // want `declaration of "current" sets the zero value; drop "= 0"`
	wait    time.Duration = 0                   // want `declaration of "wait" sets the zero value; drop "= 0"`
	handler http.Handler  = nil                 // want `declaration of "handler" sets the zero value; drop "= nil"`
	list    []int         = []int{1}            // want `declaration of "list" repeats the type of the value; drop "[]int"`
	main    server        = server{port: 1}     // want `declaration of "main" repeats the type of the value; drop "server"`
	other   *server       = &server{port: 1}    // want `declaration of "other" repeats the type of the value; drop "*server"`
	third   *server       = new(server)         // want `declaration of "third" repeats the type of the value; drop "*server"`
	closed  error         = errors.New("done")  // want `declaration of "closed" repeats the type of the value; drop "error"`
	limit   int           = 10                  // want `declaration of "limit" repeats the type of the value; drop "int"`
	title   string        = "a" + "b"           // want `declaration of "title" repeats the type of the value; drop "string"`
	size    int           = len(list)           // want `declaration of "size" repeats the type of the value; drop "int"`
	full    bool          = size > limit        // want `declaration of "full" repeats the type of the value; drop "bool"`
	letter  rune          = 'a'                 // want `declaration of "letter" repeats the type of the value; drop "rune"`
	code    int32         = 'a'                 // want `declaration of "code" repeats the type of the value; drop "int32"`
	high    level         = level(3)            // want `declaration of "high" repeats the type of the value; drop "level"`
	found   *server       = find()              // want `declaration of "found" repeats the type of the value; drop "*server"`
	cache   map[int]level = make(map[int]level) // want `declaration of "cache" repeats the type of the value; drop "map[int]level"`
	copied  *server       = other               // want `declaration of "copied" repeats the type of the value; drop "*server"`
)

func find() *server { return nil }

func generic[T any](n T) T {
	var same T = n // want `declaration of "same" repeats the type of the value; drop "T"`
	return same
}

func local(n int) {
	var total int = 0 // want `declaration of "total" sets the zero value; drop "= 0"`
	var twice int = n // want `declaration of "twice" repeats the type of the value; drop "int"`

	// want `declaration of "kept" sets the zero value; drop "= /* none */ 0"`
	var kept int = /* none */ 0

	fmt.Println(total, twice, kept)
}
