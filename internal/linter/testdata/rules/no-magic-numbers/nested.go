package sample

import "time"

func consume(values ...any) {}

func factory(size int) func() int { return nil }

// A number has no name wherever it is in an argument.
func nested(names map[int]string) {
	consume([]int{100})                 // want `extract magic number "100" into a named constant in function "nested"`
	consume(func(sizes [101]int) {})    // want `extract magic number "101" into a named constant in function "anonymous function"`
	consume([]any{factory(102)()})      // want `extract magic number "102" into a named constant in function "nested"`
	consume(map[string]int{"key": 104}) // want `extract magic number "104" into a named constant in function "nested"`
	consume(struct{ width int }{105})   // want `extract magic number "105" into a named constant in function "nested"`
	consume(names[106])                 // want `extract magic number "106" into a named constant in function "nested"`

	// Only the parts of the date itself say what they are.
	consume(time.Date(2026, 1, 2+30, 0, 0, 0, 0, time.UTC)) // want `extract magic number "2" into a named constant in function "nested"` `extract magic number "30" into a named constant in function "nested"`
}
