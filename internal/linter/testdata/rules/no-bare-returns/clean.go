package sample

func nothing(ok bool) {
	if ok {
		return
	}
}

func named() (n int, err error) {
	func() {
		return
	}()

	return n, err
}
