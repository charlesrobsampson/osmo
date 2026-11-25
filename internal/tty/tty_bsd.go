//go:build darwin || freebsd || netbsd || openbsd

package tty

import "syscall"

const termiosRequest = syscall.TIOCGETA
