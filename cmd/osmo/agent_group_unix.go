//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// ownGroup keeps the agent out of the terminal's foreground group, so ctrl-c
// typed in an editor osmo opens does not end the conversation.
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }
