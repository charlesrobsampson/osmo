//go:build unix

package main

import (
	"io"
	"syscall"
	"testing"
	"time"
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

func TestCloseEndsWhatTheAgentStarted(t *testing.T) {
	p, err := environment{}.startAgent()("sleep 30 & wait")
	if err != nil {
		t.Fatal(err)
	}
	agent := p.(*agentProcess)
	agent.grace = 50 * time.Millisecond
	p.Close()
	// The descendant holds the agent's output open until it ends.
	done := make(chan struct{})
	go func() { io.Copy(io.Discard, p.Stdout()); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("a process the agent started is still running after Close")
	}
}

func TestHangupClosesTheAgentThenEnds(t *testing.T) {
	order := make(chan string, 2)
	stop := closeOnHangup(func() { order <- "close" }, func() { order <- "end" })
	defer stop()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"close", "end"} {
		select {
		case got := <-order:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no %q after a hangup", want)
		}
	}
}
