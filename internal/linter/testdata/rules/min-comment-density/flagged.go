package sample // want `comment density is 4 percent; at least 5 expected`

import (
	"errors"
	"fmt"
)

func save(items []string) error {
	if len(items) == 0 {
		return errors.New("nothing to save")
	}

	for _, item := range items {
		fmt.Println(item)
	}

	fmt.Println("done")
	fmt.Println("bye")
	fmt.Println(len(items))
	fmt.Println(cap(items))

	return nil
}

func first(items []string) string {
	return items[0]
}
