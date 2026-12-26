package sample

import (
	_ "embed"
	"os"
	text "strings"
)

func home() string { return text.ToLower(os.Getenv("HOME")) }
