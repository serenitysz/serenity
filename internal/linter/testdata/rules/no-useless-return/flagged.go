package sample

import (
	"net/http"
	"os"
)

func plain(n int) {
	println(n)
	return
}

func lone() {
	return
}

func reason() {
	println("no more")
	return // want `the function ends here anyway, so drop this return`
}

func spaced(n int) {
	for range n {
		println(n)
	}

	// Nothing else to do.
	return
}

func oneLine() { println("one"); return }

type list[T any] []T

func (l list[T]) each(f func(T)) {
	for _, v := range l {
		f(v)
	}

	return
}

func init() {
	println("first")
	return
}

func init() {
	println("second")
	return
}

func literals(mux *http.ServeMux) {
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		return
	})

	go func() { return }()

	defer func() {
		println("done")

		func() {
			println("inner")
			return
		}()
		return
	}()

	mux.HandleFunc("/none", func(http.ResponseWriter, *http.Request) { return })
}

// The return makes it clear that nothing runs after the exit, but it does nothing.
func exits() {
	os.Exit(1)
	return
}

func ifs(n int) {
	if n > 0 {
		return
	} else {
		println(n)
	}
	return
}

// want 10 `the function ends here anyway, so drop this return`
// want 14 `the function ends here anyway, so drop this return`
// want 28 `the function ends here anyway, so drop this return`
// want 31 `the function ends here anyway, so drop this return`
// want 40 `the function ends here anyway, so drop this return`
// want 45 `the function ends here anyway, so drop this return`
// want 50 `the function ends here anyway, so drop this return`
// want 56 `the function ends here anyway, so drop this return`
// want 59 `the function ends here anyway, so drop this return`
// want 66 `the function ends here anyway, so drop this return`
// want 68 `the function ends here anyway, so drop this return`
// want 71 `the function ends here anyway, so drop this return`
// want 77 `the function ends here anyway, so drop this return`
// want 86 `the function ends here anyway, so drop this return`
