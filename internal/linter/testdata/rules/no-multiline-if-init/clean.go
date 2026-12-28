package other

import "fmt"

func call(numbers ...int) error { return nil }

func oneLine(v any) error {
	if err := call(1, 2); err != nil {
		return err
	}

	if n, ok := v.(int); ok &&
		n > 0 {
		return nil
	}

	err := call(
		1,
		2,
	)
	if err != nil {
		return err
	}

	if call(
		1,
	) != nil {
		return nil
	}

	return nil
}

// The statement of an else if has no place above it.
func elseIf(n int) {
	if n > 5 {
		fmt.Println(n)
	} else if err := call(
		n,
	); err != nil {
		fmt.Println(err)
	}
}

func others(n int) {
	switch err := call(
		n,
	); {
	case err != nil:
		fmt.Println(err)
	}

	for err := call(
		n,
	); err != nil; {
		fmt.Println(err)
	}
}
