package sample

import "testing"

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

	if _, ok := v.(int); !ok {
		println("no")
	} else {
		println(v.(int))
	}

	if _, ok := v.(int); !ok || v.(int) > 1 {
		println("no, or a big one")
	}

	if p, _ := v.(*int); p != nil {
		println(p)
	}

	if p, _ := v.(*int); p != nil && *p > 1 {
		println(p)
	}

	return n
}

// The code leaves when the assertion does not hold.
func left(t *testing.T, v any, list []any) string {
	if _, ok := v.(int); !ok {
		return ""
	}

	for _, item := range list {
		if _, ok := item.(string); !ok {
			continue
		}

		println(item.(string), v.(int))
	}

	_, ok := list[0].(bool)
	if !ok {
		t.Fatal("not a bool")
	}

	if list[0].(bool) {
		return "yes"
	}

	return "no"
}
