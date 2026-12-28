package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// TextArgument is a text that a function gets: one of its arguments, or a field of one.
type TextArgument struct {
	// Of is what is before the dot of a call, such as a package, or "".
	Of, Func string
	Index    int
	Field    string // or "" for the argument itself
}

const goName = `([\pL_][\pL\pN_]*)`

var textArgument = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`^(?:` + goName + `\.)?` + goName + `(?:\[(\d{1,2})\](?:\.` + goName + `)?)?$`)
})

// The parts that it finds.
const (
	ofPart = iota + 1
	funcPart
	indexPart
	fieldPart
)

// ParseTextArguments reads those of TextPattern.In.
func ParseTextArguments(in string) (all []TextArgument, err error) {
	for one := range strings.SplitSeq(in, ",") {
		one = strings.TrimSpace(one)

		part := textArgument().FindStringSubmatch(one)
		if part == nil {
			return nil, fmt.Errorf("%q is not a function: write fmt.Errorf, slog.Log[2] for its third argument, "+
				"or mail.Send[0].Subject for a field of one", one)
		}

		index, _ := strconv.Atoi(part[indexPart]) // "" is the first one

		all = append(all, TextArgument{part[ofPart], part[funcPart], index, part[fieldPart]})
	}

	return all, nil
}
