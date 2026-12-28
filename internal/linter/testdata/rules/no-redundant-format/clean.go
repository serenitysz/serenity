package sample

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"runtime/trace"
	"testing"
)

const usage = "usage: copy from to"

func fine(ctx context.Context, w io.Writer, in io.Reader, name string, args ...any) {
	fmt.Print("starting\n")
	fmt.Printf("%s", "starting")
	fmt.Printf("starting %s\n", name)
	fmt.Printf("100%%\n")
	fmt.Printf("a verb in \x25d")
	fmt.Printf("none is there", args...)
	fmt.Printf(usage)
	fmt.Printf("usage: " + usage)
	fmt.Fprint(w, "starting")
	fmt.Fprintf(os.Stderr, "starting %s", name)
	fmt.Fprintf(os.Stderr, name)
	fmt.Fscanf(in, "\n")
	trace.Logf(ctx, "starting %s", name)
	trace.Log(ctx, "server", "starting")
	log.Print("starting")
	log.Printf("starting %q", "all")

	_ = fmt.Sprint(name)
	_ = fmt.Sprint("a", "b")
	_ = fmt.Sprint(1)
	_ = fmt.Sprintf("a", "b")
	_ = fmt.Sprintf(name)
	_ = fmt.Errorf("another rule tells about it")
}

type logger struct{}

func (logger) Printf(text string)           {}
func (logger) Fatalf(text string)           {}
func (logger) Errorf(code int, text string) {}
func (logger) Sprintf(text string) string   { return text }
func (logger) wrapf(err error, text string) {}

func others(l logger, fmt logger, t *testing.T) {
	l.Printf("starting")
	l.Fatalf("starting")
	l.Errorf(1, "starting")
	l.wrapf(nil, "starting")
	fmt.Printf("starting")
	_ = fmt.Sprintf("starting")

	t.Errorf("got %d", 1)
	t.Error("no user")
	t.Setenv("a", "b")
}

func unknown(l interface{ Printf(string, ...any) }) {
	l.Printf("starting")
}
