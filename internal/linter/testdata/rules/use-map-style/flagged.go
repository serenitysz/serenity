package sample

import "fmt"

type config struct {
	names  map[string]string
	groups map[string][]int
}

type labels map[string]string

var global = map[string]int{} // want `use make for an empty map, not a literal`

var (
	typed map[string]int = map[string]int{} // want `use make for an empty map, not a literal`
	any1  any            = map[string]int{} // want `use make for an empty map, not a literal`
)

func forms() map[string]int {
	counts := map[string]int{} // want `use make for an empty map, not a literal`
	counts = map[string]int{}  // want `use make for an empty map, not a literal`

	fmt.Println(map[string]int{}, len(map[int]bool{})) // want `use make for an empty map, not a literal` `use make for an empty map, not a literal`

	c := config{names: map[string]string{}, groups: map[string][]int{}} // want `use make for an empty map, not a literal` `use make for an empty map, not a literal`
	c.names = map[string]string{}                                       // want `use make for an empty map, not a literal`

	list := []map[string]int{{}, map[string]int{}} // want `use make for an empty map, not a literal`
	list = append(list, map[string]int{})          // want `use make for an empty map, not a literal`

	return map[string]int{} // want `use make for an empty map, not a literal`
}

func types() {
	_ = map[string]map[string]int{}                               // want `use make for an empty map, not a literal`
	_ = map[string]struct{}{}                                     // want `use make for an empty map, not a literal`
	_ = map[struct{ x, y int }]func(int) error{}                  // want `use make for an empty map, not a literal`
	_ = map[[2]int]*config{}                                      // want `use make for an empty map, not a literal`
	_ = map[string]map[string]int{"a": map[string]int{}}          // want `use make for an empty map, not a literal`
	_ = labels(map[string]string{})                               // want `use make for an empty map, not a literal`
	_ = map[ /* before */ string]int{}                            // want `use make for an empty map, not a literal`
	_ = map[string] /* a count */ int{}                           // want `use make for an empty map, not a literal`
	_ = map[string]int{ /* A comment has no place in a call. */ } // want `use make for an empty map, not a literal`
}

func generic[K comparable, V any]() map[K]V {
	return map[K]V{} // want `use make for an empty map, not a literal`
}

func headers(items []string) {
	if seen := map[string]bool{}; len(seen) == 0 { // want `use make for an empty map, not a literal`
		fmt.Println(seen)
	}

	for range map[string]int{} { // want `use make for an empty map, not a literal`
	}

	switch counts := (map[string]int{}); len(counts) { // want `use make for an empty map, not a literal`
	}

	go func(counts map[string]int) {}(map[string]int{}) // want `use make for an empty map, not a literal`
}
