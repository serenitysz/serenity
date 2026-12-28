package sample

// want 11 `blank import of "embed" should be in package main or a test, or have a comment that says why`
// want 15 `blank import of "image/gif" should be in package main or a test, or have a comment that says why`
// want 20 `blank import of "image/jpeg" should be in package main or a test, or have a comment that says why`
// want 23 `blank import of "image/png" should be in package main or a test, or have a comment that says why`

// Nothing in this file has a go:embed.

import (
	_ "embed"
	"fmt"
	_ "time/tzdata" // for machines without the time zones

	_ "image/gif"

	// The formats that users send.
	_ "expvar"

	_ "image/jpeg"
)

import _ "image/png"

var _ = fmt.Sprint
