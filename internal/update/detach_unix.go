//go:build unix

package update

import "syscall"

// detached starts a process in a session of its own: closing the terminal does not end it.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
