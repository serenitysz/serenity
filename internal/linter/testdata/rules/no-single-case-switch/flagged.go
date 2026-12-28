package sample

import (
	"io"
	"runtime"
	"strings"
)

func values(n int, a, b bool) string {
	switch runtime.GOOS {
	case "windows": // The only one.
		return "\\"
	}

	// Four is special.
	switch m := n * 2; m {
	case 4:
		println(m)
		// Nothing else to do.
	}

	switch n = n + 1; {
	case n > 2:
		n--
	}

	switch {
	case a || b:
		println("one of them")
	}

	switch a == b {
	case true:
		println("same")
	}

	switch a && b {
	case n > 2 || n < 0:
		println("same")
	}

	switch n &^ 1 {
	case n | 1:
		println("never")
	}

	switch strings.ToLower("A") {

	case "a":

		println("lower")

	}

	return "/"
}

func types[T any](v any, t T) {
	switch v := v.(type) {
	case string:
		println(v)
	}

	switch v.(type) {
	case interface{ Close() error }:
		println("closer")
	}

	switch r := v.(type) {
	case io.Reader:
		_, _ = io.ReadAll(r)
	}

	switch v := any(t).(type) {
	case func() (int, error):
		_, _ = v()
	}

	switch v.(type) {
	case []T:
		println("list")
	}
}

func nested(list []any) {
	for _, v := range list {
		switch v := v.(type) {
		case int:
			switch v {
			case 1:
				continue
			}

			for {
				break
			}
		}
	}

outer:
	for _, v := range list {
		switch v {
		case 1:
			break outer
		case nil:
		}

		if v == 2 {
			println("two")
		} else {
			switch v {
			case 3:
				func() {
					switch v {
					case 3:
						println("three")
					case 4:
						break
					}
				}()
			}
		}
	}

label:
	switch len(list) {
	case 1:
		list = append(list, 2)
		goto label
	}
}

type point struct{ x, y int }

// An if cannot stand for these with another header alone.
func manual(p point, v any) (ok bool) {
	switch p { // want `this switch has only one case, so use an if instead`
	case point{1, 2}:
		println("one, two")
	}

	switch v := v.(type) { // want `this switch has only one case, so use an if instead`
	case bool:
		ok = v
	}

	switch w := v; w.(type) { // want `this switch has only one case, so use an if instead`
	case int:
		println(w)
	}

	switch v.(type) { // want `this switch has only one case, so use an if instead`
	case nil:
		println("nil")
	}

	switch p.x { // want `this switch has only one case, so use an if instead`
	// The first one.
	case 1:
		println("one")
	}

	switch /* the second */ p.y { // want `this switch has only one case, so use an if instead`
	case 1:
		println("one")
	}

	return ok
}

// want 10 `this switch has only one case, so use an if instead`
// want 16 `this switch has only one case, so use an if instead`
// want 22 `this switch has only one case, so use an if instead`
// want 27 `this switch has only one case, so use an if instead`
// want 32 `this switch has only one case, so use an if instead`
// want 37 `this switch has only one case, so use an if instead`
// want 42 `this switch has only one case, so use an if instead`
// want 47 `this switch has only one case, so use an if instead`
// want 59 `this switch has only one case, so use an if instead`
// want 64 `this switch has only one case, so use an if instead`
// want 69 `this switch has only one case, so use an if instead`
// want 74 `this switch has only one case, so use an if instead`
// want 79 `this switch has only one case, so use an if instead`
// want 87 `this switch has only one case, so use an if instead`
// want 89 `this switch has only one case, so use an if instead`
// want 111 `this switch has only one case, so use an if instead`
// want 126 `this switch has only one case, so use an if instead`
