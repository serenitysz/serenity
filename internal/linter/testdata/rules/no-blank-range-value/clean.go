package sample

func fine(list []string) {
	for range list {
		println("again")
	}

	for i := range list {
		println(i)
	}

	for _, text := range list {
		println(text)
	}

	for i, text := range list {
		println(i, text)
	}

	for i := range 10 {
		println(i)
	}

	for i := 0; i < 10; i++ {
		println(i)
	}
}
