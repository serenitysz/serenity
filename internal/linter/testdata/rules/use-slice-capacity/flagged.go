package sample

func names(users map[string]int, text string, ids [4]int, rest ...int) int {
	keys := make([]string, 0) // want `provide slice capacity when initializing "keys" in function "names"`
	for name := range users {
		keys = append(keys, name)
	}

	runes := []rune{} // want `provide slice capacity when initializing "runes" in function "names"`
	count := 0
	for _, r := range text {
		count++
		runes = append(runes, r)
	}

	double := make([]int, 0) // want `provide slice capacity when initializing "double" in function "names"`
	for _, id := range ids {
		double = append(double, id*count)
	}

	// The slice starts nil, which preallocating changes, so this fix is unsafe.
	var all []int // want `provide slice capacity when initializing "all" in function "names"`
	for _, n := range rest {
		all = append(all, n)
	}

	return len(keys) + len(runes) + len(double) + len(all)
}

var copied = func(items []int) []int {
	out := []int{} // want `provide slice capacity when initializing "out" in function "anonymous function"`
	for _, item := range items {
		out = append(out, item)
	}

	return out
}
