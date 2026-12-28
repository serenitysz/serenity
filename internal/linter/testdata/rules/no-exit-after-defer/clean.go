package sample

import (
	"context"
	"log"
	"os"
	"sync"
	"testing"
)

func before(f *os.File) {
	if f == nil {
		os.Exit(1)
	}

	defer f.Close()
}

// Nothing is left to do for these once the program ends.
func harmless(ctx context.Context, mu *sync.Mutex, done chan struct{}) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	mu.Lock()
	defer mu.Unlock()
	defer close(done)

	log.Fatal(ctx.Err())
}

func byHand(f *os.File) {
	defer f.Close()

	if _, err := f.Stat(); err != nil {
		f.Close()
		os.Exit(1)
	}
}

// The branch that defers ends on its own.
func branches(f *os.File, ok bool) {
	if ok {
		defer f.Close()

		return
	}

	func() {
		defer f.Close()
	}()

	os.Exit(1)
}

func inside(f *os.File) {
	defer f.Close()

	go func() {
		os.Exit(1)
	}()

	panic("a panic runs what is deferred")
}

func ends(t *testing.T, f *os.File) {
	defer f.Close()

	t.Fatal("this runs it too")
}
