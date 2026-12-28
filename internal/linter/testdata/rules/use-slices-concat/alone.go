package sample

func join(a, b []int) []int {
	return append(append([]int(nil), a...), b...) // want `use slices.Concat instead of 2 appends`
}

func joinTwice(a, b []int) ([]int, []int) {
	return append(append([]int(nil), a...), b...), append(append([]int(nil), b...), a...) // want `use slices.Concat instead of 2 appends` `use slices.Concat instead of 2 appends`
}
