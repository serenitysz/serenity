package sample

const MaxSize2 = 10

const min_size = 1

type A struct {
	URL       string
	last_seen int
	OnChange  func(Old_Value string)
}

type Pair[Key_Type any] struct{ Key Key_Type }

// Names declared in a function, and parameters, are not exported.
func Convert(In_Value int) (Out_Value int) {
	const Scale_Factor = 2

	type Local_Type struct{ Local_Field int }

	var Result_Value = Local_Type{Local_Field: In_Value * Scale_Factor}

	return Result_Value.Local_Field
}
