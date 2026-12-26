package sample

const attempts = 3

// Other packages and the -X flag of the linker can set an exported variable.
var Version = "dev"

// Only literals are considered.
var total = attempts * 2

type level int

func (l *level) raise() { *l++ }

func next() int {
	counter++

	return counter + total
}

func locals(read func(*int)) int {
	var assigned = 1
	assigned = attempts

	var addressed = 2
	read(&addressed)

	var captured = 3
	func() { captured-- }()

	// raise takes its address.
	var called level = 4
	called.raise()

	var unset int

	return assigned + addressed + captured + int(called) + unset
}
