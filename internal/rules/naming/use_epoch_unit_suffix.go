package naming

import (
	"go/ast"
	"go/token"
	"iter"
	"slices"
	"strings"

	"github.com/serenitysz/serenity/internal/rules"
)

// epochMethods give a Unix time, in the units of epochUnits.
var epochMethods = []string{"Unix", "UnixMilli", "UnixMicro", "UnixNano"}

// epochUnits has how names say each unit. Unix time is in seconds, unless something else is said.
var epochUnits = [...]struct {
	suffix string   // what the message suggests
	words  []string // say the unit anywhere in a name
	ends   []string // say it as the last word: a micro batch and the second try are no times
	parts  []string // say it inside of a word too, as in unixtime, when no word says another unit
}{
	{
		"Sec",
		[]string{"secs", "seconds"},
		[]string{"s", "sec", "second"},
		[]string{"sec", "unix", "epoch"},
	},
	{
		"Ms",
		[]string{"msec", "msecs", "millis", "millisec", "millisecs", "millisecond", "milliseconds"},
		[]string{"ms", "milli"},
		[]string{"msec", "milli"},
	},
	{
		"Us",
		[]string{"usec", "usecs", "micros", "microsec", "microsecs", "microsecond", "microseconds"},
		[]string{"us", "µs", "micro"},
		[]string{"usec", "µs", "micro"},
	},
	{
		"Ns",
		[]string{"nsec", "nsecs", "nanos", "nanosec", "nanosecs", "nanosecond", "nanoseconds"},
		[]string{"ns", "nano"},
		[]string{"nsec", "nano"},
	},
}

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
	unit := slices.Index(epochMethods, epochMethod(value))
	if unit < 0 {
		return
	}

	isEnd := func(end string) bool { return strings.HasSuffix(strings.ToLower(id.Name), end) }

	// One letter is for a few lines, which show where it comes from.
	if len(strings.TrimRight(id.Name, "0123456789")) <= 1 || slices.ContainsFunc(clockNumbers, isEnd) ||
		saysUnit(id.Name, unit) {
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

	better := withUnit(id.Name, unit)
	runner.Report(id.Pos(), rules.Issue{ArgStr1: rules.PackContext2(id.Name, better), ArgInt1: uint32(unit)})
}

// saysUnit reports whether a name says a unit, which is an index in epochUnits.
func saysUnit(name string, unit int) bool {
	saysOther := false

	for start, end := range wordsOf(name) {
		if unitOfWord(name[start:end], true) == unit {
			return true
		}

		saysOther = saysOther || unitOfWord(name[start:end], end == len(name)) >= 0
	}

	if saysOther {
		return false
	}

	lower := strings.ToLower(name)
	isPart := func(part string) bool { return strings.Contains(lower, part) }

	return strings.HasSuffix(lower, strings.ToLower(epochUnits[unit].suffix)) ||
		slices.ContainsFunc(epochUnits[unit].parts, isPart)
}

// unitOfWord returns the index in epochUnits of the unit that a word of a name says, or -1.
func unitOfWord(word string, isLast bool) int {
	word = strings.ToLower(word)

	for i, unit := range epochUnits {
		if slices.Contains(unit.words, word) || isLast && slices.Contains(unit.ends, word) {
			return i
		}
	}

	return -1
}

// withUnit returns a name that says a unit, in place of the one that it has or at its end.
func withUnit(name string, unit int) string {
	at, after := len(name), len(name)

	for start, end := range wordsOf(name) {
		if unitOfWord(name[start:end], end == len(name)) >= 0 {
			at, after = start, end
			break
		}
	}

	suffix := epochUnits[unit].suffix
	isSnake := strings.LastIndexByte(name, '_') > 0

	if isSnake && shouts(name) {
		suffix = strings.ToUpper(suffix)
	} else if isSnake || at == 0 && !ast.IsExported(name) {
		suffix = strings.ToLower(suffix)
	}

	if isSnake && at == len(name) {
		suffix = "_" + suffix
	}

	return name[:at] + suffix + name[after:]
}

// wordsOf yields where each word of a name starts and ends, without the underscores before it.
func wordsOf(name string) iter.Seq2[int, int] {
	return func(yield func(start, end int) bool) {
		for start := 0; start < len(name); {
			end := nextWord(name, start)

			word := strings.TrimLeft(name[start:end], "_")
			if word != "" && !yield(end-len(word), end) {
				return
			}

			start = end
		}
	}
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
