// Package writefile changes the text of files so that nothing is lost when that fails.
package writefile

import (
	"cmp"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// interrupted is the exit code of a process that an interrupt ended, as a shell shows it.
const interrupted = 130

// writing is held by each write, and for good by the signal that ends the process.
var writing sync.RWMutex

// Replace writes after over before, the text of the file at path. When that fails, as on a full disk, it puts
// before back, which there is room for. A signal that ends the process waits for the end of it.
func Replace(path string, before, after []byte) error {
	holdSignals()

	writing.RLock()
	defer writing.RUnlock()

	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err // @serenity-ignore no-unwrapped-errors: it has the path, and the caller says what it was for
	}

	if err = put(file, after); err != nil {
		_ = put(file, before)
	}

	return cmp.Or(err, file.Close())
}

// put makes text all that a file has.
func put(file *os.File, text []byte) error {
	if _, err := file.WriteAt(text, 0); err != nil {
		return err // @serenity-ignore no-unwrapped-errors: see Replace
	}

	return file.Truncate(int64(len(text)))
}

// holdSignals makes the signals that end the process wait for the writes that have begun.
var holdSignals = sync.OnceFunc(func() {
	signals := make(chan os.Signal, 1)

	for _, s := range []os.Signal{os.Interrupt, syscall.SIGHUP, syscall.SIGTERM} {
		if !signal.Ignored(s) { // as nohup does
			signal.Notify(signals, s)
		}
	}

	go func() {
		s := <-signals

		writing.Lock()
		signal.Reset(s)

		// The parent sees that the signal ended the process, as without all this.
		self, err := os.FindProcess(os.Getpid())
		if err == nil {
			err = self.Signal(s)
		}

		if err != nil { // Windows has no signals to send
			os.Exit(interrupted)
		}
	}()
})
