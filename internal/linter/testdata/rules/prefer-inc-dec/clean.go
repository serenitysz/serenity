package sample

func steps(n int, name string) (int, string) {
	n++
	n--
	n = 1
	n += 2
	n -= n
	n *= 1
	n = n + 1
	name += "1"

	return n, name
}
