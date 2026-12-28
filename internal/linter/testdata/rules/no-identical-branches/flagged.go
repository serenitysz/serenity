package sample

func price(member bool, amount int) int {
	if member {
		return amount * 9 / 10
	} else {
		return amount * 9 / 10
	}
}

func chain(n int) string {
	if n < 0 {
		return "small"
	} else if n < 10 {
		return "small"
	} else if n < 100 {
		return "large"
	} else {
		return "large"
	}
}

func cases(name string) int {
	switch name {
	case "a":
		println("one")
		return 1
	case "b":
		return 2
	case "c":
		println("one")
		return 1
	default:
		return 2
	}
}

func space(n int) {
	switch n {
	case 1:
		println(n)

	case 2:

		println(n)
	}
}

// want 4 `both branches do the same, so the condition decides nothing`
// want 14 `this branch does the same as the one at line 12; join them`
// want 16 `both branches do the same, so the condition decides nothing`
// want 30 `this branch does the same as the one at line 25; join them`
// want 33 `this branch does the same as the one at line 28; join them`
// want 43 `this branch does the same as the one at line 40; join them`
