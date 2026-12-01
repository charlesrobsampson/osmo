//go:build unix

package main

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// ownGroup keeps the agent out of the terminal's foreground group, so ctrl-c
// typed in an editor osmo opens does not end the conversation.
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// signalGroup reaches the agent's descendants too, which the terminal's own
// signals no longer do now that the agent has its own group.
func signalGroup(cmd *exec.Cmd, sig os.Signal) error {
	return syscall.Kill(-cmd.Process.Pid, sig.(syscall.Signal))
}

// closeOnHangup runs closeAgent and then end when the terminal goes away. The
// agent no longer shares the terminal's group, so it would not get the hangup
// itself. The returned function stops the watch.
func closeOnHangup(closeAgent, end func()) (stop func()) {
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		select {
		case <-hup:
			closeAgent()
			end()
		case <-done:
		}
	}()
	return func() { signal.Stop(hup); close(done) }
}
