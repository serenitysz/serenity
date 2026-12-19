package render

import (
	"fmt"
	"io"
	"os"
)

// Level is how a log line is tagged: its label and the label's color.
type Level struct {
	Label string
	Color string
}

var (
	Info    = Level{Label: "info", Color: Blue}
	Success = Level{Label: "done", Color: Green}
	Warning = Level{Label: "warn", Color: Yellow}
)

func Logf(w io.Writer, level Level, format string, args ...any) {
	_, _ = fmt.Fprintf(w, "%s %s\n", Tag(level.Label, level.Color, false), fmt.Sprintf(format, args...))
}

func Infof(format string, args ...any) {
	Logf(os.Stdout, Info, format, args...)
}

func Successf(format string, args ...any) {
	Logf(os.Stdout, Success, format, args...)
}

func Warnf(format string, args ...any) {
	Logf(os.Stderr, Warning, format, args...)
}
