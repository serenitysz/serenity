package rules

import (
	"errors"
	"go/scanner"
	"slices"
)

// ParseErrorIssues turns a go/parser error into parse-error issues, one per reported syntax
// error, so a file that does not parse shows up in every output format and fails the run
// instead of being skipped with a warning.
func ParseErrorIssues(path string, err error) []Issue {
	if err == nil {
		return nil
	}

	var list scanner.ErrorList
	if errors.As(err, &list) && len(list) > 0 {
		// The parser can say the same of the end of a file more than once.
		list = slices.CompactFunc(list, func(a, b *scanner.Error) bool { return *a == *b })

		issues := make([]Issue, 0, len(list))

		for _, e := range list {
			issues = append(issues, parseErrorIssue(path, e.Pos.Line, e.Pos.Column, e.Msg))
		}

		return issues
	}

	var single *scanner.Error
	if errors.As(err, &single) {
		return []Issue{parseErrorIssue(path, single.Pos.Line, single.Pos.Column, single.Msg)}
	}

	return []Issue{parseErrorIssue(path, 1, 1, err.Error())}
}

func parseErrorIssue(path string, line, column int, msg string) Issue {
	return Issue{
		ID:       ParseErrorID,
		Path:     path,
		Line:     uint32(max(line, 1)),
		Column:   uint32(max(column, 1)),
		ArgStr1:  msg,
		Severity: SeverityError,
	}
}
