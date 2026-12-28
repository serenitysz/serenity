package sample

func atLimit(items [][]int) {
	for _, list := range items {
		for _, item := range list {
			if item > 0 {
				println(item)
			}

			switch item {
			case 1:
				println(item)
			}
		}
	}
}

func external(n int) int

func early(a, b, c, d, e bool) int {
	if a {
		return 1
	}

	if b {
		return 2
	}

	if c {
		return 3
	}

	if d {
		return 4
	}

	if e {
		return 5
	}

	return 0
}

// An else if is not inside the if before it.
func chain(n int) string {
	for {
		if n < 0 {
			return "negative"
		} else if n == 0 {
			return "zero"
		} else if n == 1 {
			return "one"
		} else if n == 2 {
			return "two"
		} else if n == 3 {
			return "three"
		} else if n < 10 {
			if n%2 == 0 {
				return "few"
			}
		} else {
			return "many"
		}
	}
}

func blocks(n int) {
	{
		{
			{
				{
					if n > 0 {
						for {
							for {
							}
						}
					}
				}
			}
		}
	}
}

// What is nested in an expression is not control flow.
func values() any {
	return map[string]any{
		"a": map[string]any{
			"b": map[string]any{
				"c": []any{[]any{[]any{1}}},
			},
		},
	}
}

// A function literal starts again.
func literals(items []int, run func(func())) {
	for range items {
		if len(items) > 0 {
			for range items {
				run(func() {
					for range items {
						if len(items) > 1 {
							run(func() {
								if len(items) > 2 {
									println(items)
								}
							})
						}
					}
				})
			}
		}
	}
}
