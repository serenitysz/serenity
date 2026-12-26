package sample

func sized(items []int) []int {
	out := make([]int, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}

	return out
}

// The number of appends is not known before the loop.
func filtered(items []int) ([]int, []int) {
	even := []int{}
	for _, item := range items {
		if item%2 == 0 {
			even = append(even, item)
		}
	}

	head := []int{}
	for _, item := range items {
		if item < 0 {
			break
		}

		head = append(head, item)
	}

	return even, head
}

// These have no length to give, or may not have one.
func unsized(events chan int, n int, seq func(func(int) bool)) [][]int {
	received := []int{}
	for event := range events {
		received = append(received, event)
	}

	numbers := []int{}
	for i := range n {
		numbers = append(numbers, i)
	}

	values := []int{}
	for value := range seq {
		values = append(values, value)
	}

	return [][]int{received, numbers, values}
}

func usedBefore(items []int) []int {
	out := []int{}
	out = append(out, len(items))
	for _, item := range items {
		out = append(out, item)
	}

	return out
}

func shadowed(items []int, n int) []int {
	out := []int{}
	{
		items := n
		_ = items
	}
	for _, item := range items {
		out = append(out, item)
	}

	return out
}

// Each iteration appends as many elements as its row has.
func flattened(rows [][]int) ([]int, []int) {
	out := []int{}
	for _, row := range rows {
		out = append(out, row...)
	}

	marked := []int{}
	for _, row := range rows {
		marked = append(marked, len(row))
		marked = append(marked, row...)
	}

	return out, marked
}
