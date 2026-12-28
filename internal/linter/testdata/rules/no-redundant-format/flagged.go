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

type server struct {
	out    io.Writer
	logger *log.Logger
	plain  log.Logger
}

var std = log.New(os.Stderr, "", 0)

func (s *server) start(ctx context.Context) {
	fmt.Printf("starting\n")                // want `fmt.Printf has nothing to format here; use fmt.Print`
	fmt.Fprintf(s.out, "starting\n")        // want `fmt.Fprintf has nothing to format here; use fmt.Fprint`
	fmt.Fprintf(os.Stderr, "")              // want `fmt.Fprintf has nothing to format here; use fmt.Fprint`
	line := fmt.Appendf(nil, `raw \n text`) // want `fmt.Appendf has nothing to format here; use fmt.Append`
	// want `fmt.Appendf has nothing to format here; use fmt.Append`
	line = fmt.Appendf(line[:0], "a"+"b"+
		`c`)
	trace.Logf(ctx, "server", "starting") // want `trace.Logf has nothing to format here; use trace.Log`

	log.Printf("starting") // want `log.Printf has nothing to format here; use log.Print`
	s.logger.Printf("up")  // want `s.logger.Printf has nothing to format here; use s.logger.Print`
	s.plain.Printf("up")   // want `s.plain.Printf has nothing to format here; use s.plain.Print`

	local := log.Default()
	local.Printf("the type of what log.Default gives is not in this file")

	if len(line) == 0 {
		log.Panicf("no line") // want `log.Panicf has nothing to format here; use log.Panic`
	}

	go log.Printf("a goroutine") // want `log.Printf has nothing to format here; use log.Print`
	defer fmt.Printf(            // want `fmt.Printf has nothing to format here; use fmt.Print`
		"done", // for now
	)

	func(log *log.Logger) {
		log.Fatalf("the end") // want `log.Fatalf has nothing to format here; use log.Fatal`
	}(s.logger)
}

func texts(index int) (all []string) {
	all = append(all, fmt.Sprintf("one"), fmt.Sprint("two")) // want `fmt.Sprintf has nothing to format here; use the text itself` `fmt.Sprint has nothing to format here; use the text itself`
	all = append(all, fmt.Sprint("100% of it"))              // want `fmt.Sprint has nothing to format here; use the text itself`
	all = append(all, "x"+fmt.Sprintf("y"+"z"))              // want `fmt.Sprintf has nothing to format here; use the text itself`
	all = append(all, fmt.Sprintf("a")+fmt.Sprintf("b"))     // want `fmt.Sprintf has nothing to format here; use the text itself` `fmt.Sprintf has nothing to format here; use the text itself`
	_ = fmt.Sprintf("abc")[index]                            // want `fmt.Sprintf has nothing to format here; use the text itself`
	_ = fmt.Sprintf("a" + "bc")[index:]                      // want `fmt.Sprintf has nothing to format here; use the text itself`
	_ = map[string]string{fmt.Sprintf("a"): "a"}             // want `fmt.Sprintf has nothing to format here; use the text itself`
	_ = map[string]string{"a": fmt.Sprintf("b")}             // want `fmt.Sprintf has nothing to format here; use the text itself`
	_ = fmt.Sprintf(                                         // want `fmt.Sprintf has nothing to format here; use the text itself`
		"a comment", // stays
	)

	switch all[0] {
	case fmt.Sprintf("one"): // want `fmt.Sprintf has nothing to format here; use the text itself`
		fmt.Sprintf("nothing uses it") // want `fmt.Sprintf has nothing to format here; use the text itself`
	}

	return all
}

func check(t *testing.T, b *testing.B, tb testing.TB) {
	t.Logf("starting")      // want `t.Logf has nothing to format here; use t.Log`
	t.Errorf("no user")     // want `t.Errorf has nothing to format here; use t.Error`
	t.Errorf("no user\n")   // want `t.Errorf has nothing to format here; use t.Error`
	b.Skipf("too slow")     // want `b.Skipf has nothing to format here; use b.Skip`
	tb.Fatalf(`no "user"`)  // want `tb.Fatalf has nothing to format here; use tb.Fatal`
	log.Printf("no user\n") // want `log.Printf has nothing to format here; use log.Print`

	t.Run("in", func(t *testing.T) {
		t.Fatalf("no user") // want `t.Fatalf has nothing to format here; use t.Fatal`
	})
}
