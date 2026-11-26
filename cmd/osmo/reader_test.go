package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// fakeEnv records what would have been started.
type fakeEnv struct {
	env     environment
	started tea.Model
	input   io.Reader
	runs    int
}

func newFakeEnv(vars map[string]string, tty bool) *fakeEnv {
	f := &fakeEnv{}
	f.env = environment{
		getenv:     func(k string) string { return vars[k] },
		isTerminal: func() bool { return tty },
		start: func(m tea.Model, input io.Reader) error {
			f.started = m
			f.input = input
			f.runs++
			return nil
		},
	}
	return f
}

func write(t *testing.T, name, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func viewOf(t *testing.T, m tea.Model) string {
	t.Helper()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 60, Height: 9})
	return m.View().Content
}

func TestOpensFile(t *testing.T) {
	tests := []struct {
		name, file, text, wantView string
	}{
		{"markdown", "a.md", "# Title\n\nfirst words\n", "Title"},
		{"markdown long ext", "a.markdown", "# Title\n\nfirst words\n", "Title"},
		{"upper case ext", "A.MD", "# Title\n\nfirst words\n", "Title"},
		{"text keeps hashes", "a.txt", "# Title\n\nfirst words\n", "#"},
		{"no extension", "notes", "plain words here\n", "plain"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			code := runWith([]string{write(t, tt.file, tt.text)}, &out, &errb, f.env)
			if code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			if f.runs != 1 {
				t.Fatalf("started %d times, want 1", f.runs)
			}
			if v := viewOf(t, f.started); !strings.Contains(v, tt.wantView) {
				t.Errorf("view lacks %q:\n%s", tt.wantView, v)
			}
		})
	}
}

func TestMarkdownVersusTextParser(t *testing.T) {
	text := "# Title\n\nfirst words\n"
	md, txt := newFakeEnv(nil, true), newFakeEnv(nil, true)
	var out, errb bytes.Buffer
	runWith([]string{write(t, "a.md", text)}, &out, &errb, md.env)
	runWith([]string{write(t, "a.txt", text)}, &out, &errb, txt.env)
	// The Markdown parser drops the "#" and gives a heading for the section row.
	sectionRow := func(m tea.Model) string {
		lines := strings.Split(viewOf(t, m), "\n")
		return strings.TrimSpace(lines[len(lines)-2])
	}
	if got := sectionRow(md.started); got != "Title" {
		t.Errorf("md section row is %q, want the heading", got)
	}
	if got := sectionRow(txt.started); got != "" {
		t.Errorf("txt section row is %q, want blank", got)
	}
}

func TestStartsPausedAtZero(t *testing.T) {
	f := newFakeEnv(nil, true)
	var out, errb bytes.Buffer
	runWith([]string{write(t, "a.txt", "alpha beta\n")}, &out, &errb, f.env)
	if v := viewOf(t, f.started); !strings.Contains(v, "alpha") || !strings.Contains(v, "0%") {
		t.Errorf("not paused at the first word:\n%s", v)
	}
	if cmd := f.started.Init(); cmd != nil {
		t.Error("Init started playback")
	}
}

func TestOpenFailures(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name    string
		path    string
		tty     bool
		wantErr string
	}{
		{"missing", filepath.Join(dir, "none.md"), true, "none.md"},
		{"directory", dir, true, "osmo:"},
		{"not a terminal", write(t, "a.md", "x"), false, "terminal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, tt.tty)
			var out, errb bytes.Buffer
			code := runWith([]string{tt.path}, &out, &errb, f.env)
			if code != 1 {
				t.Errorf("code %d, want 1", code)
			}
			if !strings.Contains(errb.String(), tt.wantErr) {
				t.Errorf("stderr %q lacks %q", errb.String(), tt.wantErr)
			}
			if f.runs != 0 {
				t.Error("program started")
			}
		})
	}
}

func TestStartError(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.start = func(tea.Model, io.Reader) error { return errors.New("boom") }
	var out, errb bytes.Buffer
	if code := runWith([]string{write(t, "a.md", "x")}, &out, &errb, f.env); code != 1 {
		t.Errorf("code %d, want 1", code)
	}
	if !strings.Contains(errb.String(), "boom") {
		t.Errorf("stderr %q lacks the error", errb.String())
	}
}

func TestTermCaps(t *testing.T) {
	tests := []struct {
		name       string
		vars       map[string]string
		color, alt bool
	}{
		{"xterm", map[string]string{"TERM": "xterm-256color"}, true, true},
		{"no color", map[string]string{"TERM": "xterm", "NO_COLOR": "1"}, false, true},
		{"dumb", map[string]string{"TERM": "dumb"}, false, false},
		{"unset", nil, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vars := tt.vars
			color, alt := termCaps(func(k string) string { return vars[k] })
			if color != tt.color || alt != tt.alt {
				t.Errorf("color %v alt %v, want %v %v", color, alt, tt.color, tt.alt)
			}
		})
	}
}

func TestPlainTerminalIsPlain(t *testing.T) {
	f := newFakeEnv(map[string]string{"TERM": "dumb"}, true)
	var out, errb bytes.Buffer
	runWith([]string{write(t, "a.md", "# T\n\nsome words\n")}, &out, &errb, f.env)
	if f.started.View().AltScreen {
		t.Error("alt screen on a dumb terminal")
	}
	if v := viewOf(t, f.started); strings.Contains(v, "\x1b") {
		t.Errorf("escape codes on a dumb terminal: %q", v)
	}
}

func TestLongFlagChoosesHowALongTokenIsShown(t *testing.T) {
	// The token is a fixture string for a path: long by its three separators.
	text := "cmd/jybe/queue_test.go and more\n"
	tests := []struct {
		flag string
		want string
		not  string
	}{
		{"", "[cmd/]jybe/queue_test.go", ""},
		{"ticker", "[cmd/]jybe/queue_test.go", ""},
		{"split", "cmd/", "jybe"},
		{"whole", "cmd/jybe/queue_test.go", "["},
	}
	for _, tt := range tests {
		t.Run("long "+tt.flag, func(t *testing.T) {
			args := []string{write(t, "a.txt", text)}
			if tt.flag != "" {
				args = append([]string{"--long", tt.flag}, args...)
			}
			f := newFakeEnv(nil, true)
			var out, errb bytes.Buffer
			if code := runWith(args, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			v := viewOf(t, f.started)
			if !strings.Contains(v, tt.want) || (tt.not != "" && strings.Contains(v, tt.not)) {
				t.Errorf("view wants %q and not %q:\n%s", tt.want, tt.not, v)
			}
		})
	}
}

func TestLongFlagRejectedValueIsAUsageError(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runWith([]string{"--long", "cut", "x.txt"}, &out, &errb, newFakeEnv(nil, true).env); code != 2 {
		t.Errorf("code %d, want 2; stderr %q", code, errb.String())
	}
}
