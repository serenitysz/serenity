package sample

import (
	text "fmt"
	output "log"
)

func renamed() string {
	output.Printf("renamed") // want `output.Printf has nothing to format here; use output.Print`

	return text.Sprintf("renamed") // want `text.Sprintf has nothing to format here; use the text itself`
}
