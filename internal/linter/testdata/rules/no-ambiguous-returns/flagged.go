package sample

type point struct{ x, y int }

type box[T any] struct{ value T }

func size() (int, int) { // want `function "size" returns 2 unnamed values of type "int"; limit is 1`
	return 80, 24
}

func (p point) corners() (*point, *point, *point, error) { // want `function "corners" returns 3 unnamed values of type "*point"; limit is 1`
	return &p, &p, &p, nil
}

// The first type over the limit is reported, and only that one.
func pairs() (string, int, int, string) { // want `function "pairs" returns 2 unnamed values of type "string"; limit is 1`
	return "", 0, 0, ""
}

func indexes() (map[string][]int, map[string][]int) { // want `function "indexes" returns 2 unnamed values of type "map[string][]int"; limit is 1`
	return nil, nil
}

func boxes() (box[int], box[int]) { // want `function "boxes" returns 2 unnamed values of type "box[int]"; limit is 1`
	return box[int]{}, box[int]{}
}

func hooks() (func(a, b int) error, func(int, int) error) { // want `function "hooks" returns 2 unnamed values of type "func(int, int)(error)"; limit is 1`
	return nil, nil
}
