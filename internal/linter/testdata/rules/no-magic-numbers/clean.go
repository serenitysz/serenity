package sample

import (
	"os"
	"strconv"
	"time"
)

const timeout = 30

const (
	kilobyte = 1 << (10 * (iota + 1))
	megabyte
)

func first(items []string) string {
	const last = 9

	if len(items) == 0 || len(items) > last {
		return "12"
	}

	return items[1-1]
}

// Bases, bit sizes and permissions say what they are.
func conventional(text string) error {
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return err
	}

	return os.WriteFile(strconv.FormatInt(n, 16), nil, 0o600)
}

func release() time.Time { return time.Date(2026, time.March, 14, 9, 30, 0, 0, time.UTC) }
