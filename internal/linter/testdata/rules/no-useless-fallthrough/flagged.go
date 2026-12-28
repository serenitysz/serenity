package sample

import (
	"reflect"
	"time"
)

func isWeekend(day time.Weekday) bool {
	switch day {
	case time.Saturday:
		fallthrough
	case time.Sunday:
		return true
	}

	return false
}

func chain(n int) string {
	switch n {
	case 1:
		fallthrough
	case 2, 3:
		fallthrough

	case 4,
		5:
		fallthrough
	case 6: // The last one.
		return "few"
	case 7:
		// Seven has more to do.
		println("seven")
		fallthrough
	case 8:
		fallthrough
	case 9:
		return "many"
	}

	return ""
}

func nested(a, b string) (n int) {
	switch a {
	case "x":
		fallthrough
	case "y":
		switch n = len(b); b {
		case "p":
			fallthrough
		case "q":
			n++
		}

		fallthrough
	default:
		n++
	}

	return n
}

// The values of many cases do not fit in one line.
func isNumber(kind reflect.Kind) bool {
	switch kind {
	case reflect.Int:
		fallthrough
	case reflect.Int8:
		fallthrough
	case reflect.Int16:
		fallthrough
	case reflect.Int32:
		fallthrough
	case reflect.Int64:
		fallthrough
	case reflect.Uint:
		fallthrough
	case reflect.Uint8:
		fallthrough
	case reflect.Uint16:
		fallthrough
	case reflect.Uint32:
		fallthrough
	case reflect.Uint64:
		fallthrough
	case reflect.Uintptr:
		return true
	case reflect.Complex128:
		fallthrough
	case reflect.Complex64:
		return true
	}

	return false
}

// want 11 `this case only falls through, so list its values in the next one instead`
// want 22 `this case only falls through, so list its values in the next one instead`
// want 24 `this case only falls through, so list its values in the next one instead`
// want 28 `this case only falls through, so list its values in the next one instead`
// want 36 `this case only falls through, so list its values in the next one instead`
// want 47 `this case only falls through, so list its values in the next one instead`
// want 51 `this case only falls through, so list its values in the next one instead`
// want 68 `this case only falls through, so list its values in the next one instead`
// want 70 `this case only falls through, so list its values in the next one instead`
// want 72 `this case only falls through, so list its values in the next one instead`
// want 74 `this case only falls through, so list its values in the next one instead`
// want 76 `this case only falls through, so list its values in the next one instead`
// want 78 `this case only falls through, so list its values in the next one instead`
// want 80 `this case only falls through, so list its values in the next one instead`
// want 82 `this case only falls through, so list its values in the next one instead`
// want 84 `this case only falls through, so list its values in the next one instead`
// want 86 `this case only falls through, so list its values in the next one instead`
// want 90 `this case only falls through, so list its values in the next one instead`
