package sample

// Exactly at the limit of 80 characters: xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx.
var short = 1

func indented(ok bool) {
	if ok {
		// A tab counts as one character: xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx.
		_ = short
	}
}
