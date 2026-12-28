package render

import (
	"fmt"
	"os"
)

// colorEnabled follows FORCE_COLOR, then NO_COLOR, then whether stderr is a terminal that has colors.
var colorEnabled = detectColor(os.Getenv("FORCE_COLOR"), os.Getenv("NO_COLOR"),
	IsTerminal(os.Stderr) && os.Getenv("TERM") != "dumb")
var forceNoColor bool

func forcesColor(force string) bool { return force != "" && force != "0" && force != "false" }

func detectColor(force, noColor string, terminal bool) bool {
	if forcesColor(force) {
		return true
	}

	if noColor != "" {
		return false
	}

	return terminal
}

// IsTerminal reports whether f is a character device such as a TTY.
func IsTerminal(f *os.File) bool {
	if f == nil {
		return false
	}

	info, err := f.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}

const (
	Reset = "\033[0m"
	Bold  = "\033[1m"

	Purple = "\033[38;5;141m"
	Gray   = "\033[90m"
	Blue   = "\033[34m"
	Green  = "\033[32m"
	Red    = "\033[31m"
	Yellow = "\033[33m"
)

func SetNoColor(noColor bool) {
	forceNoColor = noColor
}

func NoColor(noColor bool) bool {
	return noColor || forceNoColor || !colorEnabled
}

func Paint(content, code string, noColor bool) string {
	if NoColor(noColor) || code == "" || content == "" {
		return content
	}

	return code + content + Reset
}

func Tag(label, code string, noColor bool) string {
	return Paint(fmt.Sprintf("%-5s", label), code, noColor)
}
