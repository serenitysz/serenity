package sample

import (
	"encoding/json"
	"time"
)

type user struct {
	name  *string
	age   *int
	tags  *[]string
	child **user
	all   *map[string]int
	hook  *func(int) *int
	next  *user
	seen  *time.Time
}

type names map[string]*string

func others(u *user, age int, all []string) *int {
	// Another use, before or after.
	first := "a"
	u.name = &first
	first = "b"

	second := "b"
	u.name = &second
	print(second)

	twice := 1
	u.age, u.next.age = &twice, &twice

	// A name of a map, or of a type that is not known, may be the variable.
	key := "key"
	_ = map[string]*string{key: &key}
	other := "other"
	_ = names{other: &other}

	// Not right before.
	far := 3
	print("something else")
	u.age = &far

	// Two in a statement, or a value with other names around it.
	a, b := 1, 2
	u.age = &a
	u.next.age = &b

	hidden := age
	{
		u.age = &hidden
	}

	{
		shown := age
		age := 4
		u.age, u.next.age = &shown, &age
		print(age)
	}

	// The copy of a loop variable.
	for _, age := range []int{1} {
		age := age
		u.age = &age
	}

	return u.age
}

// An argument may be one that the function writes to, and its name says what it is.
func arguments(data []byte, u *user) error {
	length := 4
	read(data, &length)

	want := user{}
	if err := json.Unmarshal(data, &want); err != nil {
		return err
	}

	size := int32(4)
	return write(&size)
}

// What & does without a variable, and what is hard to read in a new.
func values(u *user, n int) *user {
	tags := []string{"a"}
	u.tags = &tags

	next := user{}
	u.next = &next

	child := &user{}
	u.child = &child

	made := new(3)
	again := (new(3))
	_ = []**int{&made, &again}

	all := make(map[string]int, n)
	u.all = &all

	var hook func(int) *int = nil
	u.hook = &hook

	var zero int
	u.age = &zero

	long := time.Date(2026, 1, 2,
		3, 4, 5, 6, time.UTC)
	u.seen = &long

	return u
}

// Later, or more than once.
func later(u *user, n int) {
	i := n
	defer func() { u.age = &i }()

	count := 0
	for u.age = &count; *u.age < n; {
	}

	again := n
loop:
	u.age = &again
	if n > 3 {
		goto loop
	}

	header := n
	if u.age = &header; n > 0 {
		return
	}

	var x, y = 1, 2
	u.age = &x
	u.age = &y

	var (
		z = 1
		w = 2
	)
	u.age, u.age = &z, &w

	field := *u
	u.name = &*field.name
	u.age = &([]int{n}[0])
}

func shadowed(u *user, new func(int) *int) {
	size := 3
	u.age = &size
}

// Functions that do more, or something else.

func Pointer(at time.Time) *time.Time { return &at }
func toAny(v int) any                 { return &v }
func variadic(v ...int) *[]int        { return &v }
func two(v, w int) *int               { return &v }
func both(v int) (*int, error)        { return &v, nil }
func global(v int) *time.Duration     { return &wait }
func address(v user) *string          { return v.name }
func external(v int) *int
func (u user) pointer(v int) *int { return &v }
func unnamed(int) *int            { return &limit }
func nothing(v int)               {}
func hooks(run func(hook func(int) *int)) {
	run(func(v int) *int { return &v })
	_ = []func(int) *int{func(v int) *int { return &v }}
}

var (
	wait  = time.Second
	limit = 3
)

func read(data []byte, length *int) {}
func write(size *int32) error       { return nil }
