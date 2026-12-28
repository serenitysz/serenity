package sample

import (
	"errors"
	"fmt"
)

type options struct {
	name  string
	retry bool
}

func connect(o options, more ...int) error { return nil }

func each(f func(int) error) error { return f(1) }

func literal() error {
	if err := connect(options{ // want `the statement before the condition takes 4 lines; write it above the if`
		name:  "a",
		retry: true,
	}); err != nil {
		return err
	}

	return nil
}

func arguments() error {
	if err := connect(options{}, // want `the statement before the condition takes 2 lines; write it above the if`
		1, 2); err != nil {
		return err
	}

	return nil
}

func function() {
	if err := each(func(n int) error { // want `the statement before the condition takes 7 lines; write it above the if`
		if n > 1 {
			return errors.New("more than one")
		}

		return nil
	}); err != nil {
		fmt.Println(err)
	}
}

func assigned(err error) error {
	if err = connect(options{}, // want `the statement before the condition takes 2 lines; write it above the if`
		1); err != nil {
		return err
	} else if err = connect(options{}); err != nil {
		return err
	}

	return nil
}

func assertion(v any) bool {
	if named, ok := v.(interface { // want `the statement before the condition takes 3 lines; write it above the if`
		Name() string
	}); ok {
		return named.Name() == ""
	}

	return false
}

func onlyACall(n int) {
	if fmt.Println( // want `the statement before the condition takes 3 lines; write it above the if`
		n,
	); n > 0 {
		return
	}
}

func nested(n int) {
	if n > 0 {
		// want `the statement before the condition takes 2 lines; write it above the if`
		if text := `a
b`; n > 1 {
			fmt.Println(text)
		}
	} else {
		// The if in an else has a place above it.
		if sum := n + // want `the statement before the condition takes 2 lines; write it above the if`
			1; sum > 1 {
			fmt.Println(sum)
		}
	}

	func() {
		if sum := n /* one */ + // want `the statement before the condition takes 2 lines; write it above the if`
			/* two */ 1; sum > 1 {
			fmt.Println(sum)
		}
	}()
}
