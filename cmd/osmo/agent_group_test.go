//go:build unix

package main

import (
	"syscall"
	"testing"
)

// ctrl-c typed in the person's editor goes to the terminal's foreground group;
// an agent in it would die with the editor.
func TestAgentIsNotInTheTerminalsForegroundGroup(t *testing.T) {
	p, err := environment{}.startAgent()("sleep 30")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	pid := p.(*agentProcess).cmd.Process.Pid
	got, err := syscall.Getpgid(pid)
	if err != nil {
		t.Fatal(err)
	}
	if got == syscall.Getpgrp() {
		t.Errorf("agent %d shares osmo's process group %d, so ctrl-c in an editor reaches it", pid, got)
	}
}
