package naming

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// epochMethods give a Unix time, in the units of epochUnits.
var epochMethods = []string{"Unix", "UnixMilli", "UnixMicro", "UnixNano"}

// epochUnits has what tells the unit in a name: the end that the message suggests, other short ends, and words
// that can be anywhere. Unix time is in seconds unless something else is said.
var epochUnits = [...]struct {
	suffix string
	ends   []string
	words  []string
}{
	{"Sec", nil, []string{"sec", "unix", "epoch"}},
	{"Ms", []string{"ms"}, []string{"milli", "msec"}},
	{"Us", []string{"us", "µs"}, []string{"micro", "usec"}},
	{"Ns", []string{"ns"}, []string{"nano", "nsec"}},
}

// onlyUnits are the names that say a unit and nothing else.
var onlyUnits = strings.Fields(`ms us µs ns sec secs second seconds msec usec nsec milli millis milliseconds
	micro micros microseconds nano nanos nanoseconds`)

// clockNumbers are the ends of names for numbers that only come from the clock to be different each time, or that
// a test compares.
var clockNumbers = []string{"seed", "salt", "nonce", "suffix", "id", "got", "want"}

// UseEpochUnitSuffix reports a variable with a Unix time, which is a number, whose name does not say its unit.
func UseEpochUnitSuffix(runner *rules.Runner, node ast.Node) {
	switch n := node.(type) {
	case *ast.ValueSpec:
		if len(n.Names) == len(n.Values) {
			for i, id := range n.Names {
				checkEpoch(runner, id, n.Values[i])
			}
		}
	case *ast.AssignStmt:
		if len(n.Lhs) == len(n.Rhs) && (n.Tok == token.ASSIGN || n.Tok == token.DEFINE) {
			for i, expr := range n.Lhs {
				if id, ok := expr.(*ast.Ident); ok {
					checkEpoch(runner, id, n.Rhs[i])
				}
			}
		}
	}
}

func checkEpoch(runner *rules.Runner, id *ast.Ident, value ast.Expr) {
	i := slices.Index(epochMethods, epochMethod(value))
	if i < 0 {
		return
	}

	name, unit := strings.ToLower(id.Name), &epochUnits[i]
	isEnd := func(end string) bool { return strings.HasSuffix(name, end) }
	isPart := func(word string) bool { return strings.Contains(name, word) }

	// One letter is for a few lines, which show where it comes from.
	if len(strings.TrimRight(name, "0123456789")) <= 1 || slices.ContainsFunc(clockNumbers, isEnd) ||
		slices.ContainsFunc(unit.ends, isEnd) || slices.ContainsFunc(unit.words, isPart) {
		return
	}

	// Each branch of an if can set the same variable.
	first := false
	rules.Remember(&runner.CurrentFunc.Memo, "epoch "+id.Name, func() bool {
		first = true
		return true
	})

	if !first {
		return
	}

	better := withUnit(id.Name, unit.suffix)
	runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, better), ArgInt1: uint32(i)})
}

// withUnit returns a name with the unit of a suffix. It can end in another one, or be one.
func withUnit(name, suffix string) string {
	if slices.Contains(onlyUnits, strings.ToLower(name)) {
		return strings.ToLower(suffix)
	}

	name = strings.TrimSuffix(name, unitOf(name))
	for _, unit := range epochUnits {
		name = strings.TrimSuffix(name, unit.suffix)
	}

	return name + suffix
}

// epochMethod returns the name of the method without arguments that gives a value, through a conversion such as
// int64(t.Unix()) or more seconds, as in t.Unix() + 60.
func epochMethod(value ast.Expr) string {
	switch e := value.(type) {
	case *ast.ParenExpr:
		return epochMethod(e.X)
	case *ast.BinaryExpr:
		if _, ok := e.Y.(*ast.BasicLit); ok && (e.Op == token.ADD || e.Op == token.SUB) {
			return epochMethod(e.X)
		}
	case *ast.CallExpr:
		switch fn := e.Fun.(type) {
		case *ast.Ident:
			if len(e.Args) == 1 && rules.IsBasicType(fn.Name) {
				return epochMethod(e.Args[0])
			}
		case *ast.SelectorExpr:
			if len(e.Args) == 0 {
				return fn.Sel.Name
			}
		}
	}

	return ""
}
