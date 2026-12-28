package sample

import (
	"fmt" // for the errors
)

func commented() error {
	return fmt.Errorf("the comment would stay behind") // want `use errors.New instead of fmt.Errorf: the message has nothing to format`
}
