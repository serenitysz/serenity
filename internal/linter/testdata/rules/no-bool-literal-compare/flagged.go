package sample

type flag bool

func check(ok bool, a, b int) bool {
	if ok == true { // want `simplify boolean literal expressions in function "check"`
		return ok != true // want `simplify boolean literal expressions in function "check"`
	}

	for false != ok { // want `simplify boolean literal expressions in function "check"`
		ok = false == ok // want `simplify boolean literal expressions in function "check"`
	}

	return (a < b) == false // want `simplify boolean literal expressions in function "check"`
}

func precedence(a, b int, ok bool) bool {
	return a == b == false && ok // want `simplify boolean literal expressions in function "precedence"`
}

func literals() (bool, bool) {
	return true == false, true != false // want `simplify boolean literal expressions in function "literals"` `simplify boolean literal expressions in function "literals"`
}

// Without types these operands may not be a bool, so their fix is unsafe: x == false compiles
// for an interface, but !x does not.
func unknown(settings map[string]bool, f flag, valid func() bool) bool {
	if settings["debug"] != true { // want `simplify boolean literal expressions in function "unknown"`
		return f == true // want `simplify boolean literal expressions in function "unknown"`
	}

	return valid() == false // want `simplify boolean literal expressions in function "unknown"`
}

var enabled = true

var disabled = enabled == false // want `simplify boolean literal expressions`

var callback = func(ok bool) bool {
	return ok == true // want `simplify boolean literal expressions in function "anonymous function"`
}
