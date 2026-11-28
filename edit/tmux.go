package edit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// tmuxServer is the tmux server the caller is running in.
type tmuxServer struct {
	socket string
	pane   string // the caller's pane, so the split is next to it
}

var tmuxVersion = regexp.MustCompile(`(\d+)\.\d+`)

// findTmux returns the server to split in, or nil when the editor should take
// the terminal: not inside tmux, tmux older than 3.0, or $TMUX naming a
// server that does not answer.
func findTmux(req Request) *tmuxServer {
	env := req.getenv("TMUX")
	if env == "" {
		return nil
	}
	parts := strings.Split(env, ",")
	if len(parts) < 3 {
		return nil
	}
	t := &tmuxServer{socket: strings.Join(parts[:len(parts)-2], ","), pane: req.getenv("TMUX_PANE")}
	out, err := exec.Command("tmux", "-V").Output()
	if err != nil {
		return nil
	}
	if m := tmuxVersion.FindSubmatch(out); m != nil {
		if major, _ := strconv.Atoi(string(m[1])); major < 3 {
			return nil
		}
	}
	if err := t.command(context.Background(), "display-message", "-p", "").Run(); err != nil {
		return nil
	}
	return t
}

func (t *tmuxServer) command(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "tmux", append([]string{"-S", t.socket}, args...)...)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// run opens the editor next to the caller and waits until it closes.
func (t *tmuxServer) run(ctx context.Context, p *Prepared) error {
	id := make([]byte, 6)
	if _, err := rand.Read(id); err != nil {
		return fmt.Errorf("make wait channel: %w", err)
	}
	channel := "osmo-edit-" + hex.EncodeToString(id)
	dir, err := os.MkdirTemp("", "osmo-edit-status-")
	if err != nil {
		return fmt.Errorf("create status directory: %w", err)
	}
	defer os.RemoveAll(dir)
	status := filepath.Join(dir, "status")
	signal := fmt.Sprintf("tmux -S %s wait-for -S %s", shellQuote(t.socket), channel)
	// The trap wakes the waiter when the pane is killed, so the caller does not hang.
	script := fmt.Sprintf("finish() { %s; }; trap 'finish; exit 1' HUP TERM; %s %s; echo $? > %s; finish",
		signal, p.req.editor(), shellQuote(p.path), shellQuote(status))
	args := []string{"-P", "-F", "#{pane_id}"}
	verb := "split-window"
	switch p.req.Placement {
	case Below:
		args = append(args, "-v")
	case Window:
		verb = "new-window"
		if p.req.Title != "" {
			args = append(args, "-n", p.req.Title)
		}
	default:
		args = append(args, "-h")
	}
	if t.pane != "" && verb == "split-window" {
		args = append(args, "-t", t.pane)
	}
	args = append(args, "sh -c "+shellQuote(script))
	out, err := t.command(ctx, append([]string{verb}, args...)...).Output()
	if err != nil {
		return fmt.Errorf("tmux %s: %w", verb, err)
	}
	pane := strings.TrimSpace(string(out))
	if p.req.Title != "" && verb == "split-window" {
		t.command(ctx, "select-pane", "-t", pane, "-T", p.req.Title).Run()
	}
	if err := t.command(ctx, "wait-for", channel).Run(); err != nil {
		if ctx.Err() != nil {
			t.command(context.Background(), "kill-pane", "-t", pane).Run()
			return ctx.Err()
		}
		return fmt.Errorf("tmux wait-for: %w", err)
	}
	b, err := os.ReadFile(status)
	if err != nil || strings.TrimSpace(string(b)) != "0" {
		return errExitStatus
	}
	return nil
}
