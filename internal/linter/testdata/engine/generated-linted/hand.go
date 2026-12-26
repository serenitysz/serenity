package sample

// Fixes are written here, but not to the generated file.
func written(n int) int {
	n += 1 // want `use ++ or -- instead of += 1 or -= 1 for "n" in function "written"`

	return n
}
