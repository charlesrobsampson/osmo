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

var esc = tea.KeyPressMsg{Code: tea.KeyEscape}

// line types a command line and presses enter.
func line(s string) []tea.Msg {
	msgs := []tea.Msg{ch(':')}
	for _, r := range s {
		msgs = append(msgs, ch(r))
	}
	return append(msgs, enter)
}

// exploreRun runs osmo on one of two documents and lets steps drive each
// screen the program starts, in order; a step returns nil to leave it as is.
type exploreRun struct {
	dir     string
	store   *state.Store
	screens []tea.Model
}

func newExploreRun(t *testing.T, open string, steps ...func(tea.Model) []tea.Msg) *exploreRun {
	t.Helper()
	r := &exploreRun{dir: t.TempDir(), store: &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}}
	for name, text := range map[string]string{
		"a.md": "# Alpha\n\nfirst second third fourth fifth sixth\n",
		"b.md": "# Beta\n\nuno dos tres\n",
	} {
		if err := os.WriteFile(filepath.Join(r.dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := newFakeEnv(nil, true)
	f.env.store = r.store
	f.env.start = func(m tea.Model, _ io.Reader) error {
		r.screens = append(r.screens, m)
		if i := len(r.screens) - 1; i < len(steps) && steps[i] != nil {
			if keys := steps[i](m); keys != nil {
				r.screens[i], _ = screen(t, m, keys...)
			}
		}
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{filepath.Join(r.dir, open)}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	return r
}

func view(t *testing.T, m tea.Model) string {
	t.Helper()
	_, v := screen(t, m)
	return v
}

func TestExploreFromTheReaderStartsOnTheDocumentsFolder(t *testing.T) {
	for name, keys := range map[string][]tea.Msg{
		"key":      {ch('E')},
		":explore": line("explore"),
		":Ex":      line("Ex"),
	} {
		t.Run(name, func(t *testing.T) {
			r := newExploreRun(t, "a.md", func(tea.Model) []tea.Msg { return keys })
			if len(r.screens) < 2 {
				t.Fatalf("started %d screens, want the reader then the explorer", len(r.screens))
			}
			if _, ok := r.screens[1].(tui.Explorer); !ok {
				t.Fatalf("second screen is %T, want the explorer", r.screens[1])
			}
			v := view(t, r.screens[1])
			if !strings.Contains(v, "a.md") || !strings.Contains(v, "b.md") {
				t.Errorf("the explorer does not list the folder:\n%s", v)
			}
		})
	}
}

func TestExplorerFromTheReaderSelectsTheOpenFile(t *testing.T) {
	// b.md is not the first row, so enter reads it only if it is the selected one.
	r := newExploreRun(t, "b.md",
		func(tea.Model) []tea.Msg { return []tea.Msg{ch('E')} },
		func(tea.Model) []tea.Msg { return []tea.Msg{enter} },
	)
	if len(r.screens) != 3 || !strings.Contains(view(t, r.screens[2]), "Beta") {
		t.Fatalf("enter did not read the open document: %d screens", len(r.screens))
	}
}

func TestEscAndQuitComeBackToTheSameWord(t *testing.T) {
	for name, back := range map[string]tea.Msg{"esc": esc, "q": quit, "ctrl+c": tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		t.Run(name, func(t *testing.T) {
			r := newExploreRun(t, "a.md",
				func(tea.Model) []tea.Msg { return []tea.Msg{ch('l'), ch('E')} },
				func(tea.Model) []tea.Msg { return []tea.Msg{back} },
			)
			if len(r.screens) != 3 {
				t.Fatalf("started %d screens, want reader, explorer, reader", len(r.screens))
			}
			before, after := view(t, r.screens[0]), view(t, r.screens[2])
			if before != after || !strings.Contains(after, "first") {
				t.Errorf("not back at the same word.\nbefore:\n%s\nafter:\n%s", before, after)
			}
		})
	}
}

func TestPickingAnotherFileSavesTheOldPlaceAndReadsIt(t *testing.T) {
	r := newExploreRun(t, "a.md",
		func(tea.Model) []tea.Msg { return []tea.Msg{ch('l'), ch('E')} },
		func(tea.Model) []tea.Msg { return []tea.Msg{ch('j'), enter} },
		func(tea.Model) []tea.Msg { return []tea.Msg{ch('E')} },
		func(tea.Model) []tea.Msg { return []tea.Msg{ch('k'), enter} },
	)
	if len(r.screens) != 5 {
		t.Fatalf("started %d screens, want reader, explorer, reader, explorer, reader", len(r.screens))
	}
	if v := view(t, r.screens[2]); !strings.Contains(v, "Beta") {
		t.Errorf("the picked file is not being read:\n%s", v)
	}
	if got := r.store.Load(filepath.Join(r.dir, "a.md"), 100); got.Pos == 0 {
		t.Errorf("the position left behind was not saved: %+v", got)
	}
	if v := view(t, r.screens[4]); !strings.Contains(v, "first") {
		t.Errorf("going back to the first file did not restore it:\n%s", v)
	}
}

func TestUnsavedKeysSurviveTheRoundTrip(t *testing.T) {
	r := newExploreRun(t, "a.md",
		func(tea.Model) []tea.Msg { return append(line("map explore x"), ch('x')) },
		func(tea.Model) []tea.Msg { return []tea.Msg{esc} },
		func(tea.Model) []tea.Msg { return []tea.Msg{ch('x')} },
	)
	if len(r.screens) < 4 {
		t.Fatalf("started %d screens, want the remapped key to leave twice", len(r.screens))
	}
	if _, ok := r.screens[3].(tui.Explorer); !ok {
		t.Errorf("fourth screen is %T, want the explorer", r.screens[3])
	}
}

func TestExploreHasNoFolderForPipedText(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.stdin = strings.NewReader("piped words here\n")
	f.env.stdinData = func() bool { return true }
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if _, v := screen(t, f.started, ch('E')); !strings.Contains(v, "no file explorer") {
		t.Errorf("E did not say there is no explorer:\n%s", v)
	}
	if f.runs != 1 {
		t.Errorf("started %d screens, want the reader only", f.runs)
	}
}
