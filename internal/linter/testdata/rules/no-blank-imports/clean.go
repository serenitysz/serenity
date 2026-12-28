package sample

import (
	"fmt"

	_ "embed"

	// Images that users send have one of these formats: the comment is for the three.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "net/http/pprof" // adds its pages to the default server
	_ "time/tzdata"    /* for machines without the time zones */

	/* The driver of the database. */
	_ "example.com/driver"
)

//go:embed clean.go
var source string

func show() { fmt.Println(source) }
