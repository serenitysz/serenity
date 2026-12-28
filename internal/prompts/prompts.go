package prompts

import (
	"bufio"
	"cmp"
	"fmt"
	"os"
	"strings"

	"github.com/serenitysz/serenity/internal/exception"
	"github.com/serenitysz/serenity/internal/render"
)

var reader = bufio.NewReader(os.Stdin)

func Input(label, def string, noColor bool) (string, error) {
	fmt.Printf(
		"%s %s (%s)\n",
		render.Paint("?", render.Purple, noColor),
		render.Paint(label, render.Bold, noColor),
		def,
	)

	value, err := answer()

	return cmp.Or(value, def), err
}

// answer reads a line, the last of which can end without a line break.
func answer() (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", exception.WithHint(exception.CommandError("there is no answer to read"),
			"without a terminal, use the other flags and not --interactive")
	}

	return strings.TrimSpace(line), nil
}

func Confirm(label string, noColor bool) (bool, error) {
	fmt.Printf(
		"%s %s %s\n",
		render.Paint("?", render.Purple, noColor),
		render.Paint(label, render.Bold, noColor),
		render.Paint("(y/N)", render.Gray, noColor),
	)

	fmt.Printf("%s ", render.Paint(">", render.Blue, noColor))

	for {
		value, err := answer()
		if err != nil {
			return false, err
		}

		switch strings.ToLower(value) {
		case "y", "yes":
			return true, nil
		case "", "n", "no":
			return false, nil
		default:
			fmt.Print(render.Paint("Please answer y or n: ", render.Red, noColor))
		}
	}
}
