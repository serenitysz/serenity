package gcpolicy

import (
	"runtime"
	"testing"
)

func TestAvailableMemory(t *testing.T) {
	got := availableMemory()

	switch runtime.GOOS {
	case "linux", "darwin":
		// Any machine that runs the tests has between 256 MiB and 64 TiB.
		if got < 256<<20 || got > 64<<40 {
			t.Fatalf("implausible available memory: %d bytes", got)
		}
	default:
		if got != 0 {
			t.Fatalf("expected 0 on %s, got %d", runtime.GOOS, got)
		}
	}
}
