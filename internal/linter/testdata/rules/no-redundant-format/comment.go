package sample

import (
	"fmt" // for the texts
	"io"
)

func commented(w io.Writer) string {
	fmt.Fprintf(w, "the import stays") // want `fmt.Fprintf has nothing to format here; use fmt.Fprint`

	return fmt.Sprintf("the import would lose its use") // want `fmt.Sprintf has nothing to format here; use the text itself`
}
