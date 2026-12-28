package sample

type node struct {
	left, right *node
	value       int
}

// Each if inside another one counts one more than the one around it.
func nested(a, b, c bool) { // want `function "nested" has a cognitive complexity of 6; limit is 5`
	if a { // 1
		if b { // 2
			if c { // 3
				println(a)
			}
		}
	}
}

// An else if and an else count once, however deep they are.
func chain(n int) int { // want `function "chain" has a cognitive complexity of 6; limit is 5`
	for n > 0 { // 1
		if n == 1 { // 2
			return 1
		} else if n == 2 { // 1
			return 2
		} else if n == 3 { // 1
			return 3
		} else { // 1
			n--
		}
	}

	return n
}

// The body of an else if is as deep as that of the if.
func elseBodies(a, b, c bool) { // want `function "elseBodies" has a cognitive complexity of 7; limit is 5`
	if a { // 1
	} else if b { // 1
		if c { // 2
			println(c)
		}
	} else { // 1
		for range 3 { // 2
			println(a)
		}
	}
}

// A switch counts once, and not its cases.
func switches(value any, n int, c chan int) { // want `function "switches" has a cognitive complexity of 6; limit is 5`
	switch n { // 1
	case 0, 1, 2:
		switch value.(type) { // 2
		case int:
		case string:
		default:
			select { // 3
			case <-c:
			default:
			}
		}
	default:
	}
}

// Operators count each time that they change.
func operators(a, b, c, d, e bool) bool { // want `function "operators" has a cognitive complexity of 6; limit is 5`
	if a && b && c || d || e { // 1 + 2
		return true
	}

	same := a || b || (c || d) // 1

	return same && !(a || b) // 1 + 1
}

func (n *node) labels(items [][]int) { // want `function "labels" has a cognitive complexity of 8; limit is 5`
outer:
	for _, list := range items { // 1
		for _, item := range list { // 2
			if item == n.value { // 3
				continue outer // 1
			}
		}
	}

	for { // 1
		break
	}
}

// What is in a function literal is one deeper than the literal.
func literals(items []int) { // want `function "literals" has a cognitive complexity of 8; limit is 5`
	visit := func(item int) {
		if item > 0 { // 2
			println(item)
		}
	}

	defer func() {
		for _, item := range items { // 2
			func() {
				if item > 1 { // 4
					visit(item)
				}
			}()
		}
	}()
}

// The values before a body are not in it.
func headers(items []int) { // want `function "headers" has a cognitive complexity of 6; limit is 5`
	for i := func() int {
		if len(items) > 0 { // 2
			return 1
		}

		return 0
	}(); i < len(items) && items[i] > 0; i++ { // 1 + 1
		println(i)
	}

	switch n := len(items); n > 0 || n < 9 { // 1 + 1
	}
}

// A function that calls itself counts once more, however many calls it has.
func (n *node) sum() int { // want `function "sum" has a cognitive complexity of 6; limit is 5`
	if n == nil { // 1
		return 0
	}

	total := n.value
	if n.left != nil { // 1
		total += n.left.sum()
	}

	if n.right != nil && n.right.value > 0 { // 1 + 1
		total += n.right.sum()
	}

	for n.value > 0 { // 1
		n.value--
		total += n.sum() + n.sum() // 1
	}

	return total
}

func count[T comparable](items []T, value T) int { // want `function "count" has a cognitive complexity of 6; limit is 5`
	if len(items) == 0 { // 1
		return 0
	}

	if items[0] == value { // 1
		return 1 + count[T](items[1:], value) // 1
	} else if len(items) > 1 && items[1] == value { // 1 + 1
		goto next // 1
	}

next:
	return count(items[1:], value)
}
