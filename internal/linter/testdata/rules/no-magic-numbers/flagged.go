package sample

import (
	"strconv"
	"time"
)

var ratio = 0.5 // want `extract magic number "0.5" into a named constant`

func wait(n int) string {
	time.Sleep(30 * time.Second) // want `extract magic number "30" into a named constant in function "wait"`

	if n > 0x10 || n < -2 { // want `extract magic number "0x10" into a named constant in function "wait"` `extract magic number "2" into a named constant in function "wait"`
		n = 1_000 // want `extract magic number "1_000" into a named constant in function "wait"`
	}

	// Only the arguments themselves are conventional.
	return strconv.Itoa(n * 8) // want `extract magic number "8" into a named constant in function "wait"`
}
