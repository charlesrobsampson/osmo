package tea_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
)

func fakeEditor(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-editor")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// host is the smallest program that uses the package the way a host would.
type host struct {
	req   edit.Request
	saved []edit.Result
	done  *edittea.DoneMsg
}

func (h *host) Init() tea.Cmd { return edittea.Cmd(h.req) }

func (h *host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case edittea.SavedMsg:
		h.saved = append(h.saved, msg.Result)
	case edittea.DoneMsg:
		h.done = &msg
		return h, tea.Quit
	}
	return h, nil
}

func (h *host) View() tea.View { return tea.NewView("") }

func runHost(t *testing.T, req edit.Request) *host {
	t.Helper()
	h := &host{req: req}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := tea.NewProgram(h, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(&bytes.Buffer{})).Run()
	if err != nil {
		t.Fatalf("program: %v", err)
	}
	if h.done == nil {
		t.Fatal("no DoneMsg")
	}
	return h
}

func noEnv(string) string { return "" }

func TestCmdHandover(t *testing.T) {
	h := runHost(t, edit.Request{Text: "x\n", Editor: fakeEditor(t, `printf 'edited\n' > "$1"`), Getenv: noEnv})
	if h.done.Err != nil {
		t.Fatal(h.done.Err)
	}
	if want := (edit.Result{Text: "edited\n", Changed: true}); h.done.Result != want {
		t.Errorf("result = %+v, want %+v", h.done.Result, want)
	}
	if len(h.saved) != 0 {
		t.Errorf("saved messages outside tmux: %d", len(h.saved))
	}
}

func TestCmdCancelled(t *testing.T) {
	h := runHost(t, edit.Request{Text: "x\n", Editor: fakeEditor(t, `exit 1`), Getenv: noEnv})
	if h.done.Err != nil || !h.done.Result.Cancelled {
		t.Errorf("done = %+v", h.done)
	}
}

func TestCmdNoEditor(t *testing.T) {
	h := runHost(t, edit.Request{Text: "x\n", Editor: "osmo-no-such-editor-xyz", Getenv: noEnv})
	if h.done.Err == nil {
		t.Error("no error for a missing editor")
	}
}

func TestCmdSavesInTmux(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux is not installed")
	}
	// Unix socket paths are limited to about 104 bytes and t.TempDir is long on macOS.
	socketDir, err := os.MkdirTemp("/tmp", "osmo-tmux-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socketDir) })
	t.Setenv("TMUX_TMPDIR", socketDir)
	name := "osmo-edit-tea-test"
	run := func(args ...string) string {
		out, err := exec.Command("tmux", append([]string{"-L", name, "-f", "/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("new-session", "-d", "-x", "200", "-y", "50")
	t.Cleanup(func() { exec.Command("tmux", "-L", name, "kill-server").Run() })
	tmuxEnv := run("display-message", "-p", "#{socket_path}") + "," + run("display-message", "-p", "#{pid}") + ",0"

	dir := t.TempDir()
	// The editor saves twice and waits to be told each save was seen, so the
	// host must see two SavedMsg before DoneMsg.
	script := `
wait_for() { while [ ! -e "` + dir + `/$1" ]; do sleep 0.01; done; }
printf 'one\n' > "$1"; touch ` + dir + `/saved1; wait_for ack1
printf 'two, longer\n' > "$1"; touch ` + dir + `/saved2; wait_for ack2`
	go func() {
		for _, n := range []string{"1", "2"} {
			for {
				if _, err := os.Stat(filepath.Join(dir, "saved"+n)); err == nil {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			time.Sleep(50 * time.Millisecond)
			os.WriteFile(filepath.Join(dir, "ack"+n), nil, 0o600)
		}
	}()
	h := runHost(t, edit.Request{
		Text: "x\n", Editor: fakeEditor(t, script), Poll: 5 * time.Millisecond,
		Getenv: func(k string) string {
			if k == "TMUX" {
				return tmuxEnv
			}
			return ""
		},
	})
	if h.done.Err != nil {
		t.Fatal(h.done.Err)
	}
	if len(h.saved) != 2 || h.saved[0].Text != "one\n" || h.saved[1].Text != "two, longer\n" {
		t.Errorf("saved = %+v", h.saved)
	}
	if h.done.Result.Text != "two, longer\n" {
		t.Errorf("final text = %q", h.done.Result.Text)
	}
}

func TestCmdReportsTheExitStatus(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   int
	}{
		{"clean", `printf 'edited\n' > "$1"`, 0},
		{"exit 3", `exit 3`, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := runHost(t, edit.Request{Text: "x\n", Editor: fakeEditor(t, tt.script), Getenv: noEnv})
			if h.done.Err != nil || h.done.Exit != tt.want {
				t.Errorf("done = %+v, want exit %d and no error", h.done, tt.want)
			}
		})
	}
}

func TestCmdNoFallbackNamesTheProblem(t *testing.T) {
	h := runHost(t, edit.Request{Text: "x\n", Getenv: noEnv, NoFallback: true})
	if !errors.Is(h.done.Err, edit.ErrNoEditor) {
		t.Errorf("err = %v, want ErrNoEditor", h.done.Err)
	}
}
