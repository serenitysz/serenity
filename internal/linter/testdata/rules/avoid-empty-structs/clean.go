package sample

type user struct{ name string }

type admin struct{ user }

type blank struct{ _ int }

type closer interface{}

// Only a declared struct type counts, not struct{} inside another type.
type set map[string]struct{}

func run(done chan struct{}) {
	done <- struct{}{}
}
