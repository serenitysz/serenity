package exception

import (
	"errors"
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

// problemsError has the problems of a config file, or of several, all of them. title says what they are, and is ""
// for one that speaks for itself.
type problemsError struct {
	title    string
	problems []Problem
}

func (e problemsError) Unwrap() error { return ErrConfig }

func (e problemsError) Error() string {
	if e.title == "" {
		return e.problems[0].String()
	}

	lines := []string{e.title}
	for _, p := range e.problems {
		lines = append(lines, p.String())
	}

	return strings.Join(lines, "\n  ")
}

// ConfigProblems returns the error of a config file with these problems, or nil without any.
func ConfigProblems(problems []Problem) error {
	switch len(problems) {
	case 0:
		return nil
	case 1:
		return problemsError{"", problems}
	}

	title := strconv.Itoa(len(problems)) + " problems in the config file"
	if problems[0].Path != problems[len(problems)-1].Path { // it extends another one
		title += "s"
	}

	return problemsError{title, problems}
}

// Unchecked returns the error of a run that checked nothing in these folders, because of the problems of their
// configs, or nil without any.
func Unchecked(folders []string, problems []Problem) error {
	if len(problems) == 0 {
		return nil
	}

	const named = 3 // of the folders, and the others are counted

	if more := len(folders) - named; more > 1 {
		folders = append(folders[:named:named], strconv.Itoa(more)+" more folders")
	}

	last := len(folders) - 1
	title, configs := folders[last]+" was not checked: ", "its config"

	if last > 0 {
		title = strings.Join(folders[:last], ", ") + " and " + folders[last] + " were not checked: "
		configs = "their configs"
	}

	count := "a problem"
	if len(problems) > 1 {
		count = strconv.Itoa(len(problems)) + " problems"
	}

	return problemsError{title + count + " in " + configs, problems}
}

// Problems returns the problems of an error that ConfigProblems made, or nil.
func Problems(err error) []Problem {
	var e problemsError
	if errors.As(err, &e) {
		return e.problems
	}

	return nil
}
