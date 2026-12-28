package sample

func checked(v any, ch chan any) int {
	n, ok := v.(int)
	if !ok {
		return 0
	}

	if s, ok := v.(string); ok {
		println(s)
	}

	var b, isBool = v.(bool)
	println(b, isBool)

	switch t := v.(type) {
	case int:
		println(v.(int), t)
	}

	switch v.(type) {
	case bool, string:
		println(v.(string))
	}

	if _, ok := v.(int); ok {
		println(v.(int))
	}

	if p, _ := v.(*int); p != nil {
		println(p)
	}

	if p, _ := v.(*int); p != nil && *p > 1 {
		println(p)
	}

	return n
}
