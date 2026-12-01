//go:build linux

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// TestMain lets a test run osmo as a real process: the test binary itself,
// started with OSMO_TEST_RUN set, is the program.
func TestMain(m *testing.M) {
	if os.Getenv("OSMO_TEST_RUN") == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// ptyPair opens a pseudo terminal; the test is skipped where there is none.
func ptyPair(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	var unlock, n uint32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); e != 0 {
		t.Skipf("no pty: %v", e)
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCGPTN, uintptr(unsafe.Pointer(&n))); e != 0 {
		t.Skipf("no pty: %v", e)
	}
	slave, err = os.OpenFile("/dev/pts/"+itoa(n), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pty: %v", err)
	}
	size := [4]uint16{24, 100, 0, 0}
	syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCSWINSZ, uintptr(unsafe.Pointer(&size)))
	t.Cleanup(func() { master.Close(); slave.Close() })
	return master, slave
}

func itoa(n uint32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// screenLog collects what osmo writes to the terminal.
type screenLog struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *screenLog) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *screenLog) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("gave up waiting for %s", what)
}

// ctrl-c typed in the editor of the reply key reaches whatever is in the
// terminal's foreground group; the conversation must be outside it.
func TestCtrlCInTheEditorKeepsTheSession(t *testing.T) {
	master, slave := ptyPair(t)
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	agent := write("agent.sh", `echo '{"type":"assistant","message":{"content":[{"type":"text","text":"Shall I commit?\n"}]}}'
trap 'echo SIGINT >> '"$0"'.log; exit 130' INT
while read line; do echo "got $line" >> "$0".log; done
`)
	agentLog := agent + ".log"
	editor := write("editor.sh", "touch \"$0\".started\nsleep 30\n")

	cmd := exec.Command(os.Args[0], "converse", "--no-config", "--", "sh", agent)
	cmd.Env = append(os.Environ(), "OSMO_TEST_RUN=1", "TERM=xterm", "NO_COLOR=1", "VISUAL="+editor, "TMUX=",
		"HOME="+dir, "XDG_CONFIG_HOME="+dir, "XDG_STATE_HOME="+dir)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot give the child a terminal: %v", err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	screen := &screenLog{}
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			screen.Write(buf[:n])
			if err != nil {
				return
			}
		}
	}()

	eventually(t, "the conversation", func() bool { return strings.Contains(screen.String(), "new turn") })
	master.WriteString("a")
	eventually(t, "the editor", func() bool { _, err := os.Stat(editor + ".started"); return err == nil })
	master.WriteString("\x03")
	eventually(t, "the editor to be stopped", func() bool { return strings.Contains(screen.String(), "editor was stopped") })

	if log, _ := os.ReadFile(agentLog); strings.Contains(string(log), "SIGINT") {
		t.Errorf("ctrl-c in the editor reached the agent: %q", log)
	}
	master.WriteString("Ihello\r")
	eventually(t, "the agent to get a reply after the editor", func() bool {
		log, _ := os.ReadFile(agentLog)
		return strings.Contains(string(log), "got")
	})
	if strings.Contains(screen.String(), "the agent has ended") {
		t.Error("the session ended")
	}
}
