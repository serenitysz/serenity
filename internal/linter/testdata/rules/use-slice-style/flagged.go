package sample

import "fmt"

type config struct {
	names []string
	sizes [][]int
}

var global = make([]int, 0) // want `use a literal for an empty slice, not make`

var typed []string = make([]string, 0) // want `use a literal for an empty slice, not make`

func forms() []string {
	list := make([]string, 0)   // want `use a literal for an empty slice, not make`
	list = make([]string, 0, 0) // want `use a literal for an empty slice, not make`

	fmt.Println(make([]int, 0), len(make([]byte, 0))) // want `use a literal for an empty slice, not make` `use a literal for an empty slice, not make`

	c := config{names: make([]string, 0), sizes: make([][]int, 0)} // want `use a literal for an empty slice, not make` `use a literal for an empty slice, not make`
	c.names = append(make([]string, 0), list...)                   // want `use a literal for an empty slice, not make`

	_ = [][]int{{}, make([]int, 0)} // want `use a literal for an empty slice, not make`

	return make([]string, 0) // want `use a literal for an empty slice, not make`
}

func types() {
	_ = make([]map[string]int, 0)        // want `use a literal for an empty slice, not make`
	_ = make([]func(int) error, 0)       // want `use a literal for an empty slice, not make`
	_ = make([]struct{ x, y int }, 0)    // want `use a literal for an empty slice, not make`
	_ = make([]*config, 0)               // want `use a literal for an empty slice, not make`
	_ = make([]interface{ Name() }, 0)   // want `use a literal for an empty slice, not make`
	_ = make([]int /* the ids */, 0)     // want `use a literal for an empty slice, not make`
	_ = make( /* the ids */ []int, 0)    // want `use a literal for an empty slice, not make`
	_ = make([]int, 0 /* none, */, 0)    // want `use a literal for an empty slice, not make`
	_ = make([] /* the ids of */ int, 0) // want `use a literal for an empty slice, not make`

	// want `use a literal for an empty slice, not make`
	_ = make(
		[]struct {
			name string
		},
		0,
	)
}

func generic[T any]() []T {
	return make([]T, 0) // want `use a literal for an empty slice, not make`
}

func headers() {
	if list := make([]int, 0); len(list) == 0 { // want `use a literal for an empty slice, not make`
		fmt.Println(list)
	}

	for range make([]int, 0) { // want `use a literal for an empty slice, not make`
	}

	switch list := make([]int, 0); len(list) { // want `use a literal for an empty slice, not make`
	}
}
