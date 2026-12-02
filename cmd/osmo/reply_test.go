package main

import (
	"bytes"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/config"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

func TestRoleFlag(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    string
		errText string
	}{
		{"with follow", []string{"--follow", "--role", "charles", "thread.md"}, "charles", ""},
		{"not given", []string{"--follow", "thread.md"}, "", ""},
		{"without follow", []string{"--role", "charles", "thread.md"}, "", "--follow"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, err := parseArgs(tt.args, new(bytes.Buffer))
			if tt.errText != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errText) {
					t.Fatalf("error %v, want %q", err, tt.errText)
				}
				return
			}
			if err != nil || opts.role != tt.want {
				t.Fatalf("role %q, err %v; want %q", opts.role, err, tt.want)
			}
		})
	}
	var out bytes.Buffer
	usage(&out)
	if !strings.Contains(out.String(), "--role") {
		t.Error("usage does not list --role")
	}
}

// replyRun starts the reader on a followed file, with a fake editor that writes text.
type replyRun struct {
	t      *testing.T
	f      *fakeEnv
	m      tea.Model
	path   string
	quoted []string
	text   string
	cancel bool
	feed   *follow.Feed
}

func startReply(t *testing.T, file, cfg string, args ...string) *replyRun {
	t.Helper()
	dir := t.TempDir()
	if cfg != "" {
		if err := os.MkdirAll(filepath.Join(dir, "osmo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "osmo", "config.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := &replyRun{t: t, path: write(t, "talk", file)}
	r.f = newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": dir}, true)
	r.f.env.clock = timing.NewAutoClock()
	r.f.env.edit = func(req edit.Request) tea.Cmd {
		r.quoted = append(r.quoted, req.Context)
		return func() tea.Msg {
			return edittea.DoneMsg{Result: edit.Result{Text: r.text, Cancelled: r.cancel}}
		}
	}
	var out, errb bytes.Buffer
	var err error
	if code := runWith(append([]string{"--follow"}, append(args, r.path)...), &out, &errb, r.f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	r.m, _ = r.f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
	// run has closed its own feed by now, so a second reader of the file stands in
	// for the one a live reader has.
	env := environment{getenv: func(string) string { return "" }, clock: timing.NewAutoClock()}
	if _, r.feed, err = openFollow(source{kind: followFile, path: r.path}, config.Default(), env); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.feed.Close)
	return r
}

// press sends one key and runs what comes of it, as the runtime would.
func (r *replyRun) press(k string) {
	r.t.Helper()
	var cmd tea.Cmd
	r.m, cmd = r.m.Update(tea.KeyPressMsg{Code: []rune(k)[0], Text: k})
	for cmd != nil {
		var msg tea.Msg = cmd()
		r.m, cmd = r.m.Update(msg)
	}
}

func (r *replyRun) disk() string {
	b, err := os.ReadFile(r.path)
	if err != nil {
		r.t.Fatal(err)
	}
	return string(b)
}

// arrives is the last turn of what the followed file shows after the reply.
func (r *replyRun) arrives() convo.Turn {
	r.t.Helper()
	done := make(chan tui.FollowMsg, 1)
	go func() { done <- r.feed.Next() }()
	select {
	case msg := <-done:
		turns := msg.Result.Turns()
		return turns[len(turns)-1]
	case <-time.After(5 * time.Second):
		r.t.Fatal("the new turn never came through the follower")
		return convo.Turn{}
	}
}

func TestReplyEndToEnd(t *testing.T) {
	const markers = "=== user ===\nCan you remove the cache?\n\n=== agent id=a1 decision ===\nIt holds 2 GB. Shall I delete it?\n"
	const jsonl = `{"role":"user","text":"Can you remove the cache?"}` + "\n" + `{"role":"agent","id":"a1","needs_decision":true,"text":"It holds 2 GB. Shall I delete it?"}` + "\n"
	const thread = "=== charles id=c1 ===\nStart.\n\n=== claude id=k1 ===\nDone.\n\n=== charles id=c2 ===\nMore.\n"
	tests := []struct {
		name, file, cfg  string
		args             []string
		wantRole, wantID string
		wantTail         string
	}{
		{"markers", markers, "", nil, "user", "u1", "\n=== user id=u1 ===\nYes, delete it.\n"},
		{"json lines", jsonl, "", nil, "user", "u1", `{"role":"user","id":"u1","text":"Yes, delete it."}` + "\n"},
		{"thread file, role by flag", thread, "", []string{"--role", "charles"}, "charles", "c3", "\n=== charles id=c3 ===\nYes, delete it.\n"},
		{"thread file, role by config", thread, `{"reply": {"role": "charles"}}`, nil, "charles", "c3", "\n=== charles id=c3 ===\nYes, delete it.\n"},
		{"flag beats config", thread, `{"reply": {"role": "claude"}}`, []string{"--role", "charles"}, "charles", "c3", "\n=== charles id=c3 ===\nYes, delete it.\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := startReply(t, tt.file, tt.cfg, tt.args...)
			r.text = "Yes, delete it.\n"
			r.press("a")
			got := r.disk()
			if !strings.HasPrefix(got, tt.file) || !strings.HasSuffix(got, tt.wantTail) {
				t.Fatalf("file:\n%q\nwant it to start with the old text and end with %q", got, tt.wantTail)
			}
			if last := r.arrives(); last.Role != tt.wantRole || last.ID != tt.wantID {
				t.Errorf("the follower brought %s %s, want %s %s", last.Role, last.ID, tt.wantRole, tt.wantID)
			}
		})
	}
}

func TestReplyEndToEndWritesNothingWhenCancelled(t *testing.T) {
	const file = "=== user ===\nHello.\n"
	for name, setup := range map[string]func(*replyRun){
		"cancelled": func(r *replyRun) { r.cancel, r.text = true, "draft" },
		"empty":     func(r *replyRun) { r.text = "\n" },
	} {
		t.Run(name, func(t *testing.T) {
			r := startReply(t, file, "")
			setup(r)
			r.press("a")
			if r.disk() != file {
				t.Errorf("the file changed: %q", r.disk())
			}
		})
	}
}

func TestReplyIsRefusedWhereThereIsNoFile(t *testing.T) {
	const session = `{"type":"user","uuid":"u1","message":{"content":"Fix the build"}}` + "\n"
	t.Run("agent transcript", func(t *testing.T) {
		r := startReply(t, session, "")
		r.text = "no"
		r.press("a")
		if len(r.quoted) != 0 || r.disk() != session || !strings.Contains(viewOf(t, r.m), "cannot reply here") {
			t.Errorf("editor opened %d times, file %q, view:\n%s", len(r.quoted), r.disk(), viewOf(t, r.m))
		}
	})
	t.Run("pipe", func(t *testing.T) {
		f := newFakeEnv(nil, true)
		f.env.stdin = strings.NewReader("=== user ===\nhi\n")
		f.env.stdinData = func() bool { return true }
		f.env.clock = timing.NewAutoClock()
		var out, errb bytes.Buffer
		if code := runWith([]string{"--follow"}, &out, &errb, f.env); code != 0 {
			t.Fatalf("code %d, stderr %q", code, errb.String())
		}
		m, _ := f.started.Update(tea.WindowSizeMsg{Width: 70, Height: 14})
		m, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
		if !strings.Contains(m.View().Content, "a pipe has no file") {
			t.Errorf("view:\n%s", m.View().Content)
		}
	})
}
