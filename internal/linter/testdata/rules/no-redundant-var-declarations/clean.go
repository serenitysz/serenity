package sample

import (
	"io"
	"os"
)

const timeout int = 0

type custom struct{}

func (custom) stop() {}

var _ stopper = custom{}

var (
	first              = 1
	any1     any       = 0
	any2     any       = ""
	any3     any       = false
	small    int8      = 1
	half     float64   = 1
	stops    stopper   = custom{}
	reader   io.Reader = os.Stdin
	fromCall error     = failed()
	a, b     int       = 0, 0
	missing  float64   = second2
	byName   level     = 3
	wide     int64     = untyped
)

const untyped = 1

const second2 = 2

type failure struct{}

func (*failure) Error() string { return "" }

func failed() *failure { return nil }
