package sample

func noop() {} // want `empty block in function "noop"; remove it or add a clarifying comment`

func branches(items []int) {
	// want `empty block in function "branches"; remove it or add a clarifying comment`
	for range items {

	}

	if len(items) > 0 {
		items[0]++
		// want `empty block in function "branches"; remove it or add a clarifying comment`
	} else {
	}

	func() {}() // want `empty block in function "anonymous function"; remove it or add a clarifying comment`
}

var callback = func() {} // want `empty block in function "anonymous function"; remove it or add a clarifying comment`

func spin(kind int) {
	// want `empty block in function "spin"; remove it or add a clarifying comment`
	switch kind {
	}

	select {
	default:
		// want `empty block in function "spin"; remove it or add a clarifying comment`
		for {
		}
	}
}
