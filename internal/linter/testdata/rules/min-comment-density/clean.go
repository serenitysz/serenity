// This file has one line of comments and 19 of code: that is 5 percent.
package sample

import (
	"errors"
	"fmt"
)

func load(items []string) error {
	if len(items) == 0 {
		return errors.New("nothing to load")
	}

	for _, item := range items {
		fmt.Println(item)
	}

	fmt.Println("done")
	fmt.Println(len(items))

	return nil
}

func last(items []string) string {
	return items[len(items)-1]
}
