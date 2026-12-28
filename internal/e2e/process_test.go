package e2e

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
)

// These tests are about when things happen, which a script cannot tell.

// incConfig has a rule with a safe fix: n += 1 is n++.
const incConfig = `{ "linter": { "preset": "none", "rules": { "use-inc-dec": "warn" } } }`

func newUnixScript(t *testing.T) *script {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("it has no signals to send, and no limits for a process")
	}

	t.Parallel()

	return newScript(t)
}

// An interrupt while --write puts a fix in a file waits for the end of it: half of a text is of no use.
func TestInterruptedFix(t *testing.T) {
	s := newUnixScript(t)

	const size = 4 << 20 // writing it takes long enough to hit the middle

	before := "package a\n\nfunc F(n int) {\n\tn += 1\n}\n\nconst long = \"" + strings.Repeat("x", size) + "\"\n"
	after := strings.Replace(before, "n += 1", "n++", 1)

	s.write("serenity.json", []byte(incConfig))
	s.write("a.go", []byte(before))

	written := func() time.Time {
		info, err := os.Stat(s.path("a.go"))
		s.try(err)

		return info.ModTime()
	}

	cmd := s.process(serenity, "check", "--write")
	start, first := time.Now(), written()
	s.try(cmd.Start())

	for written().Equal(first) && time.Since(start) < enough {
	}

	s.try(cmd.Process.Signal(os.Interrupt))
	code := s.end(cmd)

	if got := s.read("a.go"); got != after {
		t.Errorf("exit code %d, with %d bytes of %d", code, len(got), len(after))
	}
}

// A fix that cannot be written, as on a full disk, leaves the file as it was, and its issues are still told.
func TestFixWithoutRoom(t *testing.T) {
	s := newUnixScript(t)

	const size = 64 << 10 // a process can be told to write less than this, in blocks of 512 or 1024 bytes

	before := "package a\n\nfunc F(n int) {\n\tn += 1\n}\n\nconst long = \"" + strings.Repeat("x", size) + "\"\n"

	s.write("serenity.json", []byte(incConfig))
	s.write("a.go", []byte(before))

	code, stdout, stderr := s.start("/bin/sh", []string{"-c", `ulimit -f 8 && exec "$0" check --write -f concise`, serenity}, s.env)
	if code != 1 || !strings.Contains(stdout, "a.go:4:2: warn use-inc-dec: ") || !strings.Contains(stderr, `could not write the fixes of `) {
		t.Errorf("exit code %d\n%s%s", code, stdout, stderr)
	}

	if s.read("a.go") != before {
		t.Error("a.go is not as it was")
	}
}

// What reads the output can go away, as head does, and a person can have enough of it. serenity then ends at
// once and says nothing.
func TestOutputThatStops(t *testing.T) {
	for name, tt := range map[string]struct {
		stop func(cmd *exec.Cmd, reader io.Closer) error
		want string
	}{
		"closed pipe": {func(_ *exec.Cmd, reader io.Closer) error { return reader.Close() }, "signal: broken pipe"},
		"interrupt":   {func(cmd *exec.Cmd, _ io.Closer) error { return cmd.Process.Signal(os.Interrupt) }, "signal: interrupt"},
	} {
		for _, format := range []string{"concise", "json", "pretty"} {
			t.Run(name+"/"+format, func(t *testing.T) {
				s := newUnixScript(t)

				// More than a pipe holds, so serenity is still writing when it happens.
				s.write("a.go", []byte("package a\n\n"+strings.Repeat("func _(a, b, c, d, e, f int) {}\n", 3000)))

				reader, writer, err := os.Pipe()
				s.try(err)

				defer reader.Close()

				var other bytes.Buffer

				cmd := s.process(serenity, "check", "--max-issues", "0", "-f", format)
				if cmd.Stdout, cmd.Stderr = writer, &other; format == "pretty" { // it is on stderr
					cmd.Stdout, cmd.Stderr = &other, writer
				}

				s.try(cmd.Start())
				s.try(writer.Close())

				_, err = io.ReadFull(reader, make([]byte, 100))
				s.try(err)
				s.try(tt.stop(cmd, reader))
				s.end(cmd)

				if got := cmd.ProcessState.String(); got != tt.want || other.Len() > 0 {
					t.Errorf("got %q, want %q\n%s", got, tt.want, &other)
				}
			})
		}
	}
}

// An interrupt also ends an update that waits for a server.
func TestInterruptedUpdate(t *testing.T) {
	s := newUnixScript(t)

	server, err := net.Listen("tcp", "127.0.0.1:0")
	s.try(err)

	defer server.Close()

	s.env = append(s.env, "HTTP_PROXY=http://"+server.Addr().String())

	var out bytes.Buffer

	cmd := s.process(serenity, "update")
	cmd.Stdout, cmd.Stderr = &out, &out
	s.try(cmd.Start())

	asked, err := server.Accept()
	s.try(err)

	defer asked.Close()

	s.try(cmd.Process.Signal(os.Interrupt))
	s.end(cmd)

	if got := cmd.ProcessState.String(); got != "signal: interrupt" || out.Len() > 0 {
		t.Errorf("got %q\n%s", got, &out)
	}
}

// Runs at the same time share the cache, as those of an editor and of a hook do, and each says the same.
func TestRunsAtTheSameTime(t *testing.T) {
	t.Parallel()

	s := newScript(t)

	for i := range 20 {
		s.write(fmt.Sprintf("p%d/a.go", i), fmt.Appendf(nil, "package p\n\nfunc F%d(a, b, c, d, e, f int) {}\n", i))
	}

	args := []string{"check", "-f", "concise", "--max-issues", "0"}
	_, want, _ := s.start(serenity, args, append(s.env, "SERENITY_CACHE_DIR="+s.path("../other")))

	for range 3 { // without a cache, and then with the one that the runs before left
		var (
			runs [6]*exec.Cmd
			outs [len(runs)]bytes.Buffer
		)

		for i := range runs {
			runs[i] = s.process(serenity, args...)
			runs[i].Stdout, runs[i].Stderr = &outs[i], &outs[i]
			s.try(runs[i].Start())
		}

		for i, cmd := range runs {
			if code := s.end(cmd); code != 1 || outs[i].String() != want {
				t.Errorf("exit code %d\n%s", code, difference(want, outs[i].String()))
			}
		}
	}
}
