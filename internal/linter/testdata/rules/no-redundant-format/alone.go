package sample

import "fmt"

func alone() string { return fmt.Sprintf("alone") } // want `fmt.Sprintf has nothing to format here; use the text itself`
