package edit_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charlesrobsampson/osmo/edit"
)

// privateTmux starts a tmux server of its own, so the test never touches the
// person's sessions, and returns the $TMUX value of a pane in it. It skips
// when tmux is not installed.
func privateTmux(t *testing.T) (tmuxEnv string, tmux func(args ...string) string) {
	t.Helper()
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
	name := fmt.Sprintf("osmo-edit-test-%d", os.Getpid())
	tmux = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-L", name, "-f", "/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	tmux("new-session", "-d", "-x", "200", "-y", "50")
	t.Cleanup(func() { exec.Command("tmux", "-L", name, "kill-server").Run() })
	return fmt.Sprintf("%s,%s,0", tmux("display-message", "-p", "#{socket_path}"), tmux("display-message", "-p", "#{pid}")), tmux
}

func TestTmuxSplit(t *testing.T) {
	tmuxEnv, tmux := privateTmux(t)
	tests := []struct {
		name      string
		placement edit.Placement
		script    string
		want      edit.Result
		wantPanes int // panes in the first window while the editor is open
	}{
		{"beside", edit.Beside, `printf 'from beside\n' > "$1"`, edit.Result{Text: "from beside\n", Changed: true}, 2},
		{"below", edit.Below, `printf 'from below\n' > "$1"`, edit.Result{Text: "from below\n", Changed: true}, 2},
		{"window", edit.Window, `printf 'from window\n' > "$1"`, edit.Result{Text: "from window\n", Changed: true}, 1},
		{"unchanged", edit.Beside, `true`, edit.Result{Text: "x\n"}, 2},
		{"non-zero exit", edit.Beside, `printf 'kept\n' > "$1"; exit 2`, edit.Result{Text: "kept\n", Changed: true, Cancelled: true}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panes := filepath.Join(t.TempDir(), "panes")
			socket := strings.SplitN(tmuxEnv, ",", 2)[0]
			script := fakeEditor(t, `tmux -S '`+socket+`' list-panes -t 0 | wc -l > `+panes+"\n"+tt.script)
			got, err := edit.Run(context.Background(), edit.Request{
				Text: "x\n", Placement: tt.placement, Title: "osmo test",
				Editor: script,
				Getenv: func(k string) string {
					if k == "TMUX" {
						return tmuxEnv
					}
					return ""
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("result = %+v, want %+v", got, tt.want)
			}
			b, _ := os.ReadFile(panes)
			if n := strings.TrimSpace(string(b)); n != fmt.Sprint(tt.wantPanes) {
				t.Errorf("panes while the editor was open = %q, want %d", n, tt.wantPanes)
			}
			if left := tmux("list-panes", "-a", "-F", "#{pane_id}"); strings.Count(left, "\n") != 0 {
				t.Errorf("panes left behind: %q", left)
			}
		})
	}
}

func TestTmuxCancelledByContext(t *testing.T) {
	tmuxEnv, tmux := privateTmux(t)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := edit.Run(ctx, edit.Request{
		Text: "x", Editor: fakeEditor(t, `exec sleep 30`),
		Getenv: func(k string) string {
			if k == "TMUX" {
				return tmuxEnv
			}
			return ""
		},
	})
	if err != context.DeadlineExceeded {
		t.Errorf("err = %v, want deadline exceeded", err)
	}
	if left := tmux("list-panes", "-a", "-F", "#{pane_id}"); strings.Count(left, "\n") != 0 {
		t.Errorf("panes left behind: %q", left)
	}
}

func TestTmuxWindowOpensInTheCallersSession(t *testing.T) {
	tmuxEnv, tmux := privateTmux(t)
	callerSession := tmux("display-message", "-p", "#{session_id}")
	callerPane := tmux("list-panes", "-t", callerSession, "-F", "#{pane_id}")
	tmux("new-session", "-d", "-s", "other") // the most recently used session is not the caller's
	socket := strings.SplitN(tmuxEnv, ",", 2)[0]
	seen := filepath.Join(t.TempDir(), "session")
	editor := fakeEditor(t, `tmux -S '`+socket+`' display-message -p -t "$TMUX_PANE" '#{session_id}' > `+seen)

	_, err := edit.Run(context.Background(), edit.Request{
		Text: "x\n", Placement: edit.Window, Editor: editor,
		Getenv: func(k string) string {
			switch k {
			case "TMUX":
				return tmuxEnv
			case "TMUX_PANE":
				return callerPane
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(seen); strings.TrimSpace(string(b)) != callerSession {
		t.Errorf("the editor window opened in session %q, want the caller's %q", strings.TrimSpace(string(b)), callerSession)
	}
}

func TestTmuxPaneClosedUnderTheEditorCancels(t *testing.T) {
	tmuxEnv, tmux := privateTmux(t)
	started := filepath.Join(t.TempDir(), "started")
	original := tmux("list-panes", "-a", "-F", "#{pane_id}")
	go func() {
		for {
			if _, err := os.Stat(started); err == nil {
				for _, pane := range strings.Fields(tmux("list-panes", "-a", "-F", "#{pane_id}")) {
					if pane != original {
						tmux("kill-pane", "-t", pane)
					}
				}
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	got, err := edit.Run(context.Background(), edit.Request{
		Text: "x\n", Placement: edit.Window,
		Editor: fakeEditor(t, `touch `+started+`; sleep 30`),
		Getenv: func(k string) string {
			if k == "TMUX" {
				return tmuxEnv
			}
			return ""
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Cancelled {
		t.Errorf("result = %+v, want cancelled", got)
	}
}
