package sample

import "errors"

var ErrClosed = errors.New("closed")

var (
	errOpen     = errors.New("open")
	_           = errors.New("nobody sees it")
	wrap        = errors.Unwrap(ErrClosed)
	message     = "text"
	code, state int
	list        = []error{errors.New("in a list")}
	made        = func() error { return errors.New("later") }()
)

func open() error {
	closed := errors.New("closed")
	var failed = errors.New("failed")

	return errors.Join(closed, failed)
}
