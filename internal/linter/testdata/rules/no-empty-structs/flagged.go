package sample

type marker struct{} // want `struct "marker" is empty; add fields or use an explicit marker type`

type (
	first struct { // want `struct "first" is empty; add fields or use an explicit marker type`
		// A comment is not a field.
	}
	second struct{ id int }
)

func local() any {
	type key struct{} // want `struct "key" is empty; add fields or use an explicit marker type`

	return key{}
}
