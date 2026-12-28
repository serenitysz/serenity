package sample

import "os"

func apply(mode string) (workers int) {
	switch mode { // want `this switch does not say what happens when no case matches; add a default`
	case "fast":
		workers = 16
	case "slow":
		workers = 1
	}

	return workers
}

func conditions(n int) int {
	switch { // want `this switch does not say what happens when no case matches; add a default`
	case n > 10:
		return 10
	case n < 0:
		n = 0
	}

	return n
}

func types(v any) string {
	switch v := v.(type) { // want `this switch does not say what happens when no case matches; add a default`
	case string:
		return v
	case error:
		println(v.Error())
	}

	switch n := 1; v.(type) { // want `this switch does not say what happens when no case matches; add a default`
	case int:
		println(n)
	case nil:
	}

	return ""
}

func ends(n int, list []int) int {
	// One of the cases goes on.
	switch n { // want `this switch does not say what happens when no case matches; add a default`
	case 1:
		return 1
	case 2:
		if n > 2 {
			return 2
		}
	case 3:
		os.Exit(3)
	}

	for range list {
		switch n { // want `this switch does not say what happens when no case matches; add a default`
		case 1:
			continue
		case 2:
			if n > 1 {
				break
			}

			return 2
		}

	inner:
		switch n { // want `this switch does not say what happens when no case matches; add a default`
		case 1:
			return 1
		case 2:
			for {
				break inner
			}
		}
	}

	switch n { // want `this switch does not say what happens when no case matches; add a default`
	case 1:
		println("one")
		fallthrough
	case 2:
		switch { // want `this switch does not say what happens when no case matches; add a default`
		case n > 1:
			println("more")
		case n > 0:
			println("one")
		}
	}

	return n
}
