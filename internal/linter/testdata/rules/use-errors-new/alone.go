package sample

import "fmt"

func alone() error { return fmt.Errorf("alone") } // want `use errors.New instead of fmt.Errorf: the message has nothing to format`
