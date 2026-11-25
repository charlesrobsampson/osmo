// Package tty answers one question the standard library cannot: is this file
// a terminal. os.ModeCharDevice is not enough, because /dev/null and other
// character devices have it too.
package tty

import (
	"os"
	"syscall"
	"unsafe"
)

// IsTerminal reports whether f is a terminal, using the termios ioctl.
// It returns false on platforms where the ioctl is not wired up, so callers
// take their plain-text path.
func IsTerminal(f *os.File) bool {
	if termiosRequest == 0 {
		return false
	}
	rc, err := f.SyscallConn()
	if err != nil {
		return false
	}
	ok := false
	_ = rc.Control(func(fd uintptr) {
		var t syscall.Termios
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, termiosRequest, uintptr(unsafe.Pointer(&t)))
		ok = e == 0
	})
	return ok
}
