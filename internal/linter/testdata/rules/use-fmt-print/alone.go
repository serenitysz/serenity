package sample

func alone() {
	println("no imports at all") // want `println may leave the language; use fmt.Fprintln(os.Stderr, ...)`
}
