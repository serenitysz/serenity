package bestpractices

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
	"github.com/serenitysz/serenity/internal/rules/scope"
)

// dateNumbers is how many numbers time.Date takes, before the location.
const dateNumbers = 7

// The messages of UseDecimalDates.
const (
	notDecimal = iota
	octal
	plusSign
)

// UseDecimalDates reports a number of a call of time.Date that is not in decimal digits. A zero in front makes
// it octal: 010 is 8.
func UseDecimalDates(runner *rules.Runner, node ast.Node) {
	call := node.(*ast.CallExpr)
	if len(call.Args) != dateNumbers+1 || !scope.Is(runner, call.Fun, "time", "Date") {
		return
	}

	for _, arg := range call.Args[:dateNumbers] {
		sign, isSigned := arg.(*ast.UnaryExpr)
		if isSigned {
			arg = sign.X
		}

		lit, ok := arg.(*ast.BasicLit)
		if !ok {
			continue
		}

		if isSigned && sign.Op == token.ADD {
			runner.ReportFixable(sign.Pos(), rules.Issue{ArgInt1: plusSign, ArgStr1: "+" + lit.Value},
				runner.Replace(sign.Pos(), lit.Pos(), ""))

			continue
		}

		n, err := strconv.ParseInt(lit.Value, 0, 64)
		if err != nil || lit.Value[0] != '0' {
			continue
		}

		decimal, digits := strconv.FormatInt(n, 10), strings.TrimLeft(lit.Value[1:], "0_")
		issue := rules.Issue{ArgInt1: notDecimal, ArgStr1: rules.PackContext2(lit.Value, decimal)}

		switch {
		case digits == "" || digits == decimal: // 0, 00 and 07 read the same
		case digits[0] <= '9':
			issue.ArgInt1 = octal
			runner.Report(lit.Pos(), issue) // the author may mean the digits: nothing tells
		default:
			runner.ReportFixable(lit.Pos(), issue, runner.Replace(lit.Pos(), lit.End(), decimal))
		}
	}
}
