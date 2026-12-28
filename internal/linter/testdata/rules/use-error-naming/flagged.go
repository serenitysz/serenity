package sample

import (
	"errors"
	"fmt"
)

var NotFound = errors.New("not found") // want `error "NotFound" should have a name such as "ErrNotFound"`

var (
	TimeoutError = errors.New("timeout")                 // want `error "TimeoutError" should have a name such as "ErrTimeout"`
	closedErr    = fmt.Errorf("closed: %w", NotFound)    // want `error "closedErr" should have a name such as "errClosed"`
	ErrOpen, bad = errors.New("open"), errors.New("bad") // want `error "bad" should have a name such as "errBad"`
	_hidden      = errors.New("hidden")                  // want `error "_hidden" should have a name such as "errHidden"`
	élan         = errors.New("élan")                    // want `error "élan" should have a name such as "errÉlan"`
)
