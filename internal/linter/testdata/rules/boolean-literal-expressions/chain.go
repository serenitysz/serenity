package sample

// Each comparison of a chain is an issue, and one run fixes them all.
func chain(ok bool, settings map[string]bool) bool {
	kept := ok == true == true              // want `simplify boolean literal expressions in function "chain"` `simplify boolean literal expressions in function "chain"`
	negated := ok == false == false != true // want `simplify boolean literal expressions in function "chain"` `simplify boolean literal expressions in function "chain"` `simplify boolean literal expressions in function "chain"`
	constant := true == true == false       // want `simplify boolean literal expressions in function "chain"` `simplify boolean literal expressions in function "chain"`

	// Only the comparison with an operand of unknown type needs --unsafe.
	mixed := settings["debug"] == true == false // want `simplify boolean literal expressions in function "chain"` `simplify boolean literal expressions in function "chain"`

	return kept && negated && constant && mixed
}
