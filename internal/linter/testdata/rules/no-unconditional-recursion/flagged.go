package sample

type celsius int

func (c celsius) String() string {
	return c.String() + "C" // want `String calls itself here every time that it runs, so it never ends`
}

func (c *celsius) Set(n int) {
	c.Set(n) // want `Set calls itself here every time that it runs, so it never ends`
}

func forever() {
	println("again")
	forever() // want `forever calls itself here every time that it runs, so it never ends`
}

func generic[T any](v T) {
	generic[T](v) // want `generic calls itself here every time that it runs, so it never ends`
}

func argument(n int) int {
	return max(argument(n-1), 1) // want `argument calls itself here every time that it runs, so it never ends`
}

func condition(n int) int {
	if condition(n-1) > 0 { // want `condition calls itself here every time that it runs, so it never ends`
		return 1
	}

	return 0
}

func loop(n int) {
	for {
		println(n)
		loop(n + 1) // want `loop calls itself here every time that it runs, so it never ends`
	}
}

func now(n int) {
	func() {
		now(n) // want `now calls itself here every time that it runs, so it never ends`
	}()
}

func deferred() {
	defer deferred() // want `deferred calls itself here every time that it runs, so it never ends`
}

func fallsOn(n int) {
	switch n {
	case 1:
		println("one")
	}

	fallsOn(n) // want `fallsOn calls itself here every time that it runs, so it never ends`
}
