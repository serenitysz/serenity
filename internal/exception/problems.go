package exception

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Problem is one thing wrong in a config file, with what to write instead when it is known.
type Problem struct {
	Path string `json:"path"`
	// Line and Column count from 1, the column in bytes.
	Line   int `json:"line"`
	Column int `json:"column"`
	// Key is the full name of the setting, such as issues.max.
	Key        string `json:"key,omitempty"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

func (p Problem) String() string {
	return p.Path + ":" + strconv.Itoa(p.Line) + ":" + strconv.Itoa(p.Column) + ": " + p.Message
}

// problemsError is a config file with problems, all of them.
type problemsError struct{ problems []Problem }

func (e problemsError) Unwrap() error { return ErrConfig }

func (e problemsError) Error() string {
	if len(e.problems) == 1 {
		return e.problems[0].String()
	}

	var b strings.Builder

	fmt.Fprintf(&b, "%d problems in the config file", len(e.problems))

	if e.problems[0].Path != e.problems[len(e.problems)-1].Path { // it extends another one
		b.WriteByte('s')
	}

	for _, p := range e.problems {
		b.WriteString("\n  ")
		b.WriteString(p.String())
	}

	return b.String()
}

// ConfigProblems returns the error of a config file with these problems, or nil without any.
func ConfigProblems(problems []Problem) error {
	if len(problems) == 0 {
		return nil
	}

	return problemsError{problems}
}

// Problems returns the problems of an error that ConfigProblems made, or nil.
func Problems(err error) []Problem {
	var e problemsError
	if errors.As(err, &e) {
		return e.problems
	}

	return nil
}
