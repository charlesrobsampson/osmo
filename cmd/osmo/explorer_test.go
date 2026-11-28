package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

func explorerDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{
		"alpha.md":  "# Alpha\n\nfirst second third\n",
		"notes.txt": "plain words here\n",
		"photo.bin": "ab\x00cd",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// screen drives m with keys the way the program would, running what it asks
// for, and returns the screen.
func screen(t *testing.T, m tea.Model, keys ...tea.Msg) (tea.Model, string) {
	t.Helper()
	queue := []tea.Cmd{func() tea.Msg { return tea.WindowSizeMsg{Width: 60, Height: 9} }}
	for _, k := range keys {
		queue = append(queue, func() tea.Msg { return k })
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		if batch, ok := c().(tea.BatchMsg); ok {
			queue = append(batch, queue...)
			continue
		}
		var next tea.Cmd
		m, next = m.Update(c())
		queue = append([]tea.Cmd{next}, queue...)
	}
	return m, m.View().Content
}

var (
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	quit  = tea.KeyPressMsg{Code: 'q', Text: "q"}
)

func TestBareOsmoOnATerminalOpensTheExplorer(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return explorerDir(t), nil }
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if f.runs != 1 {
		t.Fatalf("started %d times, want 1", f.runs)
	}
	if _, ok := f.started.(tui.Explorer); !ok {
		t.Fatalf("started %T, want the explorer", f.started)
	}
	_, v := screen(t, f.started)
	for _, want := range []string{"alpha.md", "notes.txt", "4 words", "show: text"} {
		if !strings.Contains(v, want) {
			t.Errorf("screen lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "photo.bin") {
		t.Errorf("a binary file shows in the default state:\n%s", v)
	}
}

func TestBareOsmoWithoutATerminalDoesNothing(t *testing.T) {
	tests := []struct {
		name string
		tty  bool
		cwd  bool
	}{
		{"no terminal", false, true},
		{"nowhere to look", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeEnv(nil, tt.tty)
			if tt.cwd {
				f.env.getwd = func() (string, error) { return explorerDir(t), nil }
			}
			var out, errb bytes.Buffer
			if code := runWith(nil, &out, &errb, f.env); code != 0 || out.Len() != 0 || errb.Len() != 0 || f.runs != 0 {
				t.Errorf("code %d, runs %d, stdout %q, stderr %q", code, f.runs, out.String(), errb.String())
			}
		})
	}
}

func TestExplorerPicksAFileThenComesBack(t *testing.T) {
	dir := explorerDir(t)
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return dir, nil }
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	var seen []tea.Model
	f.env.start = func(m tea.Model, _ io.Reader) error {
		seen = append(seen, m)
		switch len(seen) {
		case 1:
			screen(t, m, enter) // alpha.md is the first file
		case 3:
			screen(t, m, quit)
		}
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if len(seen) != 3 {
		t.Fatalf("started %d times, want explorer, reader, explorer", len(seen))
	}
	if _, ok := seen[1].(tui.Model); !ok {
		t.Fatalf("second screen is %T, want the reader", seen[1])
	}
	if _, v := screen(t, seen[1]); !strings.Contains(v, "Alpha") {
		t.Errorf("the reader is not on alpha.md:\n%s", v)
	}
	if last, ok := f.env.store.Last(); !ok || filepath.Base(last) != "alpha.md" {
		t.Errorf("last document is %q", last)
	}
}

func TestExplorerQuitEndsTheProgram(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return explorerDir(t), nil }
	f.env.start = func(m tea.Model, _ io.Reader) error {
		f.runs++
		screen(t, m, quit)
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 || f.runs != 1 {
		t.Errorf("code %d after %d runs, stderr %q", code, f.runs, errb.String())
	}
}

func TestExplorerStartFailure(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return explorerDir(t), nil }
	f.env.start = func(tea.Model, io.Reader) error { return io.ErrClosedPipe }
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 1 || !strings.Contains(errb.String(), "osmo:") {
		t.Errorf("code %d, stderr %q", code, errb.String())
	}
}

func TestPipedTextBeatsTheExplorer(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return explorerDir(t), nil }
	f.env.stdin = strings.NewReader("piped words\n")
	f.env.stdinData = func() bool { return true }
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if _, ok := f.started.(tui.Model); !ok {
		t.Errorf("started %T, want the reader on the piped text", f.started)
	}
}

func TestExplorerKeepsItsPlaceAfterReading(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sub/story.md", "sub/other.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("some words here"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return dir, nil }
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	var back string
	calls := 0
	f.env.start = func(m tea.Model, _ io.Reader) error {
		calls++
		switch calls {
		case 1:
			screen(t, m, enter, tea.KeyPressMsg{Code: 'j', Text: "j"}, tea.KeyPressMsg{Code: 'j', Text: "j"}, enter) // open sub/, pick story.md
		case 3:
			_, back = screen(t, m)
		}
		return nil
	}
	var out, errb bytes.Buffer
	runWith(nil, &out, &errb, f.env)
	if calls != 3 || !strings.Contains(back, ">   story.md") || !strings.Contains(back, "other.md") {
		t.Errorf("after %d runs the explorer came back as:\n%s", calls, back)
	}
}
