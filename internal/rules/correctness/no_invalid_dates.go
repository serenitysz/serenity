package correctness

import (
	"go/ast"
	"go/token"
	"strconv"
	"time"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// The messages of NoInvalidDates.
const (
	noSuchPart = iota
	noLocation
)

// The places of the parameters of time.Date.
const (
	yearAt = iota
	monthAt
	dayAt
	hourAt
	_
	_
	_
	locationAt
)

// dateParts has what time.Date takes, in its order. A year can have any value, and a second can be a leap one.
//
// @serenity-ignore no-magic-numbers: each one stands next to its name
var dateParts = [locationAt]struct {
	name     string
	min, max int
}{
	{name: "year"}, {"month", 1, 12}, {"day", 1, 31}, {"hour", 0, 23}, {"minute", 0, 59}, {"second", 0, 60},
	{"nanosecond", 0, 1e9 - 1},
}

// NoInvalidDates reports a call of time.Date with numbers that no date has. It gives another date instead of
// an error, and panics when the location is nil.
func NoInvalidDates(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if len(call.Args) != locationAt+1 || !scope.Is(runner, call.Fun, "time", "Date") {
		return
	}

	if last := call.Args[locationAt]; scope.IsNamed(last, "nil") {
		runner.Report(last.Pos(), rules.Issue{ArgInt1: noLocation})
	}

	year, hasYear := constant(runner, call.Args[yearAt])
	if !hasYear {
		year = 0 // a leap one
	}

	month, hasMonth := constant(runner, call.Args[monthAt])
	day, hasDay := constant(runner, call.Args[dayAt])

	first := monthAt
	if hasYear && hasMonth && hasDay && year|month|day == 0 {
		first = hourAt // only the time of the day matters
	}

	for i := first; i < locationAt; i++ {
		n, ok := constant(runner, call.Args[i])
		part := dateParts[i]
		where := ""

		if i == dayAt {
			switch {
			case n == 0 && !(hasYear && hasMonth):
				continue // the last day of the month before, which can be another one each year
			case hasMonth && month >= 1 && month <= dateParts[monthAt].max:
				part.max = time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
				where = " in " + time.Month(month).String()
			}
		}

		if ok && (n < part.min || n > part.max) {
			runner.Report(call.Args[i].Pos(), rules.Issue{ArgStr1: rules.PackContext2(part.name, strconv.Itoa(n)+where)})
		}
	}
}

// constant returns the value of a number, with its sign, or of a month of the package time.
func constant(runner *rules.Runner, expr ast.Expr) (int, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		n, err := strconv.ParseInt(e.Value, 0, 0)
		return int(n), err == nil
	case *ast.UnaryExpr:
		n, ok := constant(runner, e.X)
		if e.Op == token.SUB {
			n = -n
		}

		return n, ok && (e.Op == token.SUB || e.Op == token.ADD)
	case *ast.SelectorExpr:
		for m := time.January; m <= time.December; m++ {
			if e.Sel.Name == m.String() && scope.Is(runner, e, "time", e.Sel.Name) {
				return int(m), true
			}
		}
	}

	return 0, false
}
