package sample

// A package below a disallowed one, or with the same last element, is another package.
import (
	"log/slog"

	"example.com/log"
)

func audit(message string) {
	slog.Info(message)
	log.Write(message)
}
