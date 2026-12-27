package sample

func branches(items []int, seen map[string]bool) {
	// want `empty block in function "branches"; remove it or add a clarifying comment`
	for range items {

	}

	// want `empty block in function "branches"; remove it or add a clarifying comment`
	for range seen {
	}

	if len(items) > 0 {
		items[0]++
		// want `empty block in function "branches"; remove it or add a clarifying comment`
	} else {
	}

	// want `empty block in function "branches"; remove it or add a clarifying comment`
	if len(items) > 1 {
	}
}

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
