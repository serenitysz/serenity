package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A script has commands, one in each line, and below them the files of its project, each under a line with
// its name: -- a.go --. It runs in a folder of its own, $WORK, and with none of the environment of who runs
// the tests. go test ./internal/e2e -run Scripts/fix/ runs a folder of them.
//
//	!1 serenity check -f concise
//	cmp stdout want.txt
//
// The commands are those of the table below. A command that ends with another exit code than 0 has it in
// front, after !. In front of the others, ! asks for the opposite. [unix], [windows], [linux], [darwin] and
// [root] before a command are for some systems and users only, and [!unix] is for the others.
//
// What serenity prints is compared with cmp, whole, or with a pattern, and a script that does not look at all
// that it got fails. -update writes the files of cmp again: read what changed. In them, $WORK, $CACHE, $TIME,
// $COMMIT, $GO and $SYSTEM stand for what is another one each time or in other places, and ␛ for the escape
// character.
//
// Whatever a script is about, each run of serenity is also checked for what holds for all of them: see audit
// and again.
var commands = map[string]func(s *script, not string, args []string){
	"serenity": func(s *script, not string, args []string) { s.serenity(not, args) },
	"git":      func(s *script, not string, args []string) { s.git(not, args) },

	// The output of the last command.
	"stdout": func(s *script, not string, args []string) { s.match(not, s.look(&s.stdout), args[0]) },
	"stderr": func(s *script, not string, args []string) { s.match(not, s.look(&s.stderr), args[0]) },

	// cmp stdout want.txt, or a file: cmp a.go a.golden. grep looks for a pattern in a file.
	"cmp":  func(s *script, _ string, args []string) { s.compare(args[0], args[1]) },
	"grep": func(s *script, not string, args []string) { s.match(not, s.read(args[1]), args[0]) },

	"exists": func(s *script, not string, args []string) { s.exists(not, args[0]) },
	// wait is for what a process in the background writes: wait bin/log 'pattern'.
	"wait": func(s *script, _ string, args []string) { s.wait(args[0], args[1]) },
	// mode matches the mode of a file or a link, such as -rw-r--r--.
	"mode": func(s *script, not string, args []string) { s.match(not, s.mode(args[0]), args[1]) },

	"cd":    func(s *script, _ string, args []string) { s.enter(args[0]) },
	"chmod": func(s *script, _ string, args []string) { s.chmod(args[0], args[1]) },
	"cp":    func(s *script, _ string, args []string) { s.write(args[1], []byte(s.read(args[0]))) },
	"env":   func(s *script, _ string, args []string) { s.env = append(s.env, args...) },
	"link":  func(s *script, _ string, args []string) { s.link(args[0], args[1]) },
	"mkdir": func(s *script, _ string, args []string) { s.try(os.MkdirAll(s.path(args[0]), 0o755)) },
	"pipe":  func(s *script, _ string, args []string) { s.try(exec.Command("mkfifo", s.path(args[0])).Run()) },
	"mv":    func(s *script, _ string, args []string) { s.try(os.Rename(s.path(args[0]), s.path(args[1]))) },
	"rm":    func(s *script, _ string, args []string) { s.try(os.RemoveAll(s.path(args[0]))) },
	"skip":  func(s *script, _ string, args []string) { s.Skip(args[0]) },
	"stdin": func(s *script, _ string, args []string) { s.stdin = args[0] },

	// write makes a file of texts, for what the files below cannot have: write a.go "package a\r\n".
	// A number after a text repeats it.
	"write": func(s *script, _ string, args []string) { s.write(args[0], repeated(args[1:])) },

	// releases starts a server that has these versions, the latest one first.
	"releases": func(s *script, _ string, args []string) { s.releases(args) },
	// terminal makes serenity run in a terminal, which has stdout and stderr: stdout is then the text of both.
	// With terminal stderr, stdout goes elsewhere. Only the tests for Linux have one.
	"terminal": func(s *script, _ string, args []string) { s.terminal = strings.Join(append(args, "on"), " ") },
	// formats checks that every output format says the same about a run.
	"formats": func(s *script, not string, args []string) { s.formats(not, args) },
}

func TestScripts(t *testing.T) {
	t.Parallel()

	paths, err := filepath.Glob("testdata/*/*.txt")
	if err != nil || len(paths) == 0 {
		t.Fatalf("no scripts: %v", err)
	}

	for _, path := range paths {
		name := strings.TrimSuffix(filepath.ToSlash(path), ".txt")

		t.Run(strings.TrimPrefix(name, "testdata/"), func(t *testing.T) {
			t.Parallel()

			s := newScript(t)
			s.run(path)
		})
	}
}

// script is a script that runs.
type script struct {
	*testing.T
	root  string // everything about it is below this folder
	dir   string // where its commands run
	env   []string
	stdin string // for the next command
	at    string // the file, the line and the text of the command

	binary   string // the serenity that it runs
	terminal string // "" without one

	stdout, stderr output
	files          []file // the ones of its text
}

// output is what a command printed, and whether the script looked at it.
type output struct {
	text string
	seen bool
}

type file struct {
	name string
	data string
}

func newScript(t *testing.T) *script {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	s := &script{T: t, root: root, dir: filepath.Join(root, "work"), binary: serenity}
	s.try(os.Mkdir(s.dir, 0o755))

	home := filepath.Join(root, "home")
	nowhere := "http://127.0.0.1:1" // a port without a server: nothing here uses the network

	s.env = []string{
		"PATH=" + tools, "HOME=" + home, "USERPROFILE=" + home, "LOCALAPPDATA=" + home,
		"TMPDIR=" + root, "TEMP=" + root, "TMP=" + root,
		"SERENITY_CACHE_DIR=" + filepath.Join(root, "cache"), "GOMAXPROCS=4",
		"SERENITY=" + serenity,      // for a hook of git
		"GORACE=atexit_sleep_ms=10", // with -race, or else each run waits for a second at its end
		"HTTP_PROXY=" + nowhere, "HTTPS_PROXY=" + nowhere,
		"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES=" + root,
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com",
		// Or else a commit goes on in the background, in a folder that is about to go.
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false",
	}

	if dir := coverage(); dir != "" {
		s.env = append(s.env, "GOCOVERDIR="+dir)
	}

	return s
}

func (s *script) run(path string) {
	s.Helper()

	text, err := os.ReadFile(path)
	s.try(err)

	commands, files := parse(string(text))
	s.files = slices.Clone(files)

	for _, file := range files {
		s.write(file.name, []byte(file.data))
	}

	for i, line := range strings.Split(commands, "\n") {
		s.at = fmt.Sprintf("%s:%d: %s", path, i+1, line)
		s.command(line)
	}

	s.at = path + ": at the end"
	s.settle()

	if *update && !s.Failed() && !slices.Equal(s.files, files) {
		s.try(os.WriteFile(path, []byte(commands+format(s.files)), 0o644))
	}
}

var fileName = regexp.MustCompile(`(?m)^-- (.+) --\n`)

// parse splits the text of a script into its commands and its files.
func parse(text string) (commands string, files []file) {
	text = strings.ReplaceAll(text, "\r\n", "\n") // git makes them so on Windows
	names := fileName.FindAllStringSubmatchIndex(text, -1)

	for i, at := range names {
		end := len(text)
		if i+1 < len(names) {
			end = names[i+1][0]
		}

		files = append(files, file{text[at[2]:at[3]], text[at[1]:end]})
	}

	if len(names) > 0 {
		text = text[:names[0][0]]
	}

	return text, files
}

func format(files []file) string {
	var b strings.Builder

	for _, file := range files {
		fmt.Fprintf(&b, "-- %s --\n%s", file.name, file.data)
	}

	return b.String()
}

func (s *script) command(line string) {
	s.Helper()

	words := s.words(line)

	for len(words) > 0 && strings.HasPrefix(words[0], "[") {
		if !s.holds(strings.Trim(words[0], "[]")) {
			return
		}

		words = words[1:]
	}

	if len(words) == 0 {
		return
	}

	not := ""
	if strings.HasPrefix(words[0], "!") {
		not, words = words[0], words[1:]
	}

	run := commands[words[0]]
	if run == nil {
		s.fail("there is no command %q", words[0])
	}

	defer func() {
		if err := recover(); err != nil {
			s.fail("the command cannot run with these words: %v", err)
		}
	}()

	run(s, not, words[1:])
}

// words splits a line as a shell does. 'text' is taken as it is, and "text" is a string of Go. $WORK and $CACHE
// are only replaced outside of quotes.
func (s *script) words(line string) (words []string) {
	s.Helper()

	for line = strings.TrimSpace(line); line != "" && line[0] != '#'; line = strings.TrimSpace(line) {
		var (
			word string
			ok   = true
		)

		switch line[0] {
		case '\'':
			word, line, ok = strings.Cut(line[1:], "'")
		case '"':
			quoted, err := strconv.QuotedPrefix(line)
			word, _ = strconv.Unquote(quoted)
			line, ok = line[len(quoted):], err == nil
		default:
			word, line, _ = strings.Cut(line, " ")
			root := filepath.ToSlash(s.root) // git wants file://C:/work
			word = strings.NewReplacer("$WORK", root+"/work", "$CACHE", root+"/cache").Replace(word)
		}

		if !ok {
			s.fail("a quote without its end")
		}

		words = append(words, word)
	}

	return words
}

// holds reports whether a condition is met: the name of a system, unix or root, or the opposite after !.
func (s *script) holds(condition string) bool {
	name, not := strings.CutPrefix(condition, "!")
	met := name == runtime.GOOS

	switch name {
	case "unix":
		met = runtime.GOOS != "windows"
	case "root":
		met = os.Getuid() == 0
	}

	return met != not
}

// serenity runs the binary. A run that ends with an issue or an error has its exit code in not.
func (s *script) serenity(not string, args []string) {
	s.Helper()

	code, stdout, stderr := s.execute(s.binary, not, args)
	s.audit(args, code, stdout, stderr)
	s.again(args, code, stdout, stderr)

	s.stdout, s.stderr = output{text: s.clean(stdout)}, output{text: s.clean(stderr)}
	s.stdin = ""
}

func (s *script) git(not string, args []string) {
	s.Helper()

	if tools == "" {
		s.Skip("there is no git")
	}

	s.execute("git", not, args)
}

// execute runs a program and returns its exit code and what it printed. It fails the script when the exit code
// is not the one after the ! in not, or 0 without it.
func (s *script) execute(program, not string, args []string) (code int, stdout, stderr string) {
	s.Helper()
	s.settle()

	want, _ := strconv.Atoi(strings.TrimPrefix(not, "!"))
	code, stdout, stderr = s.start(program, args, s.env)

	if code != want {
		s.fail("exit code %d, want %d\n%s%s", code, want, stdout, stderr)
	}

	return code, stdout, stderr
}

func (s *script) start(program string, args, env []string) (code int, stdout, stderr string) {
	s.Helper()

	var out, errs bytes.Buffer

	cmd := s.process(program, args...)
	cmd.Env, cmd.Stdout, cmd.Stderr = env, &out, &errs

	if s.terminal == "" {
		s.try(cmd.Start())
		return s.end(cmd), out.String(), errs.String()
	}

	screen, printed, err := newTerminal()
	s.try(err)

	both := s.terminal != "stderr on"
	if cmd.Stderr = screen; both {
		cmd.Stdout = screen
	}

	s.try(cmd.Start())
	code = s.end(cmd)
	screen.Close()

	if both {
		return code, printed(), ""
	}

	return code, out.String(), printed()
}

// newTerminal returns a terminal to print to, and what gives all that it got, once it is closed.
var newTerminal func() (screen *os.File, printed func() string, err error)

// process returns a program to run in the folder of the script.
func (s *script) process(program string, args ...string) *exec.Cmd {
	if program == "git" {
		program = filepath.Join(tools, program)
	}

	cmd := exec.Command(program, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = s.dir, s.env, strings.NewReader(s.stdin)

	return cmd
}

// enough is how long a program can run, on a slow machine that does more: here it takes milliseconds.
const enough = 30 * time.Second

// end waits for a program that runs, and returns its exit code. It fails the test when that takes too long.
func (s *script) end(cmd *exec.Cmd) (code int) {
	s.Helper()

	stop := time.AfterFunc(enough, func() { _ = cmd.Process.Kill() })
	_ = cmd.Wait() // the exit code tells

	if !stop.Stop() {
		s.fail("it did not end in %s", enough)
	}

	return cmd.ProcessState.ExitCode()
}

// settle fails a script that does not look at something that its last command printed.
func (s *script) settle() {
	s.Helper()

	for _, out := range []output{s.stdout, s.stderr} {
		if out.text != "" && !out.seen {
			s.fail("the script does not look at this, which the command before printed:\n%s", out.text)
		}
	}
}

func (s *script) look(out *output) string {
	out.seen = true
	return out.text
}

func (s *script) match(not, text, pattern string) {
	s.Helper()

	re, err := regexp.Compile("(?m)" + pattern)
	if err != nil {
		s.fail("%v", err)
	}

	if re.MatchString(text) == (not != "") {
		s.fail("no match, or one that must not be, in:\n%s", text)
	}
}

// compare compares the output or a file with one of the script, which -update writes again.
func (s *script) compare(what, name string) {
	s.Helper()

	got := ""

	switch what {
	case "stdout":
		got = s.look(&s.stdout)
	case "stderr":
		got = s.look(&s.stderr)
	default:
		got = s.clean(s.read(what))
	}

	if got != "" && !strings.HasSuffix(got, "\n") {
		s.fail("use a pattern: %s does not end with a line break, as the files of a script do", what)
	}

	i := slices.IndexFunc(s.files, func(f file) bool { return f.name == name })
	if i < 0 {
		i = len(s.files)
		s.files = append(s.files, file{name: name})
	}

	if want := s.files[i].data; *update {
		s.files[i].data = got
	} else if got != want {
		s.fail("%s is not as %s has it:\n%s", what, name, difference(want, got))
	}
}

// difference returns the lines between the first and the last that are not the same.
func difference(want, got string) string {
	a, b := strings.SplitAfter(want, "\n"), strings.SplitAfter(got, "\n")

	for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
		a, b = a[1:], b[1:]
	}

	for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}

	return "want\n" + strings.Join(a, "") + "\ngot\n" + strings.Join(b, "")
}

var (
	place = regexp.MustCompile(`\$(WORK|CACHE)[^\s\x1b"':;,]*`)
	stamp = regexp.MustCompile(`\d{4}-\d\d-\d\d[ T]\d\d:\d\d(:\d\d(\.\d+)?)?Z?`)
	sha   = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
)

// clean replaces what is not the same each time and everywhere.
func (s *script) clean(text string) string {
	for name, folder := range map[string]string{"$WORK": "work", "$CACHE": "cache"} {
		path := filepath.Join(s.root, folder)
		slashes := filepath.ToSlash(path)
		quoted := strings.ReplaceAll(path, `\`, `\\`)
		uri := "/" + strings.TrimPrefix(slashes, "/") // of file:///C:/work
		text = strings.NewReplacer(uri, name, quoted, name, path, name, slashes, name).Replace(text)
	}

	if host, err := os.Hostname(); err == nil {
		text = strings.ReplaceAll(text, "file://"+host, "file://") // a link on Windows does not have it
	}

	if runtime.GOOS == "windows" {
		text = place.ReplaceAllStringFunc(text, func(path string) string {
			return strings.TrimSuffix(strings.ReplaceAll(strings.ReplaceAll(path, `\\`, "/"), `\`, "/"), exe())
		})
	}

	text = sha.ReplaceAllLiteralString(stamp.ReplaceAllLiteralString(text, "$TIME"), "$COMMIT")

	return strings.NewReplacer(
		"\x1b", "␛", runtime.Version(), "$GO", runtime.GOOS+"/"+runtime.GOARCH, "$SYSTEM",
	).Replace(text)
}

// enter changes the folder as a shell does, which also says how the person got there: maybe through a link.
func (s *script) enter(name string) {
	s.dir = s.path(name)
	s.env = append(s.env, "PWD="+s.dir)
}

func (s *script) exists(not, name string) {
	s.Helper()

	if _, err := os.Lstat(s.path(name)); errors.Is(err, fs.ErrNotExist) == (not == "") {
		s.fail("%s: want it to exist: %v", name, not == "")
	}
}

func (s *script) wait(name, pattern string) {
	s.Helper()

	text := ""

	for start := time.Now(); time.Since(start) < enough; time.Sleep(time.Millisecond) {
		data, _ := os.ReadFile(s.path(name)) // it may not be there yet
		if text = string(data); regexp.MustCompile("(?m)" + pattern).MatchString(text) {
			return
		}
	}

	s.fail("%s still has %q", name, text)
}

func (s *script) link(name, target string) {
	s.Helper()

	err := os.Symlink(filepath.FromSlash(target), s.path(name))
	if err != nil && runtime.GOOS == "windows" {
		s.Skipf("this user cannot make links: %v", err)
	}

	s.try(err)
}

func (s *script) mode(name string) string {
	s.Helper()

	info, err := os.Lstat(s.path(name))
	s.try(err)

	return info.Mode().String()
}

func (s *script) chmod(mode, name string) {
	s.Helper()

	bits, err := strconv.ParseUint(mode, 8, 32)
	s.try(err)

	path := s.path(name) // of the folder that the script is in now
	s.try(os.Chmod(path, fs.FileMode(bits)))
	s.Cleanup(func() { _ = os.Chmod(path, 0o755) }) // or else its folder cannot be removed
}

func (s *script) read(name string) string {
	s.Helper()

	data, err := os.ReadFile(s.path(name))
	s.try(err)

	return string(data)
}

func (s *script) write(name string, data []byte) {
	s.Helper()
	s.try(os.MkdirAll(filepath.Dir(s.path(name)), 0o755))
	s.try(os.WriteFile(s.path(name), data, 0o644))
}

// repeated joins texts, each as many times as the number after it says.
func repeated(words []string) []byte {
	var b bytes.Buffer

	for i, word := range words {
		if times, err := strconv.Atoi(word); err == nil && i > 0 {
			b.WriteString(strings.Repeat(words[i-1], times-1)) // it is there once already
		} else {
			b.WriteString(word)
		}
	}

	return b.Bytes()
}

func (s *script) path(name string) string {
	path := filepath.FromSlash(name)
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.dir, path)
	}

	// The file of the cache has a hash for a name: $CACHE/*.idx.
	if found, _ := filepath.Glob(path); len(found) == 1 {
		return found[0]
	}

	if _, err := os.Stat(path + exe()); err == nil {
		return path + exe() // bin/serenity
	}

	return path
}

func (s *script) try(err error) {
	s.Helper()

	if err != nil {
		s.fail("%v", err)
	}
}

func (s *script) fail(message string, args ...any) {
	s.Helper()

	const most = 60 // to see what is wrong without the whole schema

	lines := strings.SplitAfterN(fmt.Sprintf(message, args...), "\n", most+1)
	if len(lines) > most {
		lines[most] = "...\n"
	}

	s.Fatalf("%s\n%s", s.at, strings.Join(lines, ""))
}
