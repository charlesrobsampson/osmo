package tui

import (
	"fmt"
	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/state"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

var findFiles = map[string]string{
	"story.md":                  "# Story\n\nonce upon a time",
	"notes.txt":                 "some notes",
	"docs/in.md":                "just four words here",
	"docs/deep/ripple.md":       "water",
	"archive/old-story.md":      "older words",
	"node_modules/pkg/story.md": "never shown",
}

var (
	keyEsc       = tea.KeyPressMsg{Code: tea.KeyEscape}
	keyEnter     = tea.KeyPressMsg{Code: tea.KeyEnter}
	keyBackspace = tea.KeyPressMsg{Code: tea.KeyBackspace}
	keyDown      = tea.KeyPressMsg{Code: tea.KeyDown}
	keyUp        = tea.KeyPressMsg{Code: tea.KeyUp}
)

// keys plays what a user types: each string is typed as text, and a key
// message is pressed as it is.
func (e Explorer) keys(t *testing.T, input ...any) Explorer {
	t.Helper()
	for _, in := range input {
		switch v := in.(type) {
		case string:
			for _, r := range v {
				m, cmd := e.Update(press(r))
				e = m.(Explorer).settle(t, cmd)
			}
		case tea.KeyPressMsg:
			m, cmd := e.Update(v)
			e = m.(Explorer).settle(t, cmd)
		}
	}
	return e
}

func has(e Explorer, want ...string) bool {
	s := e.screen()
	for _, w := range want {
		if !strings.Contains(s, w) {
			return false
		}
	}
	return true
}

func TestExplorerFilter(t *testing.T) {
	tests := []struct {
		name     string
		keys     []any
		want     []string // on the screen
		absent   []string
		wantDone []string
	}{
		{"typing cuts the list", []any{"/", "st"}, []string{"filter: st", "story.md"}, []string{"notes.txt", "docs/"}, nil},
		{"any case", []any{"/", "STORY"}, []string{"story.md"}, []string{"notes.txt"}, nil},
		{"q is text while typing", []any{"/", "q"}, []string{"filter: q"}, nil, nil},
		{"enter keeps the filter and goes back to the list", []any{"/", "st", keyEnter, "q"}, nil, nil, []string{""}},
		{"enter then enter opens the file", []any{"/", "story", keyEnter, keyEnter}, nil, nil, []string{"story.md"}},
		{"the filter stays shown after enter", []any{"/", "st", keyEnter}, []string{"filter: st", "story.md"}, []string{"notes.txt"}, nil},
		{"esc while typing clears it", []any{"/", "st", keyEsc}, []string{"notes.txt", "story.md"}, []string{"filter:"}, nil},
		{"esc after enter clears it", []any{"/", "st", keyEnter, keyEsc}, []string{"notes.txt"}, []string{"filter:"}, nil},
		{"backspace edits", []any{"/", "stx", keyBackspace}, []string{"filter: st_", "story.md"}, nil, nil},
		{"nothing matches", []any{"/", "zzz"}, []string{"nothing matches"}, []string{"story.md"}, nil},
		{"a folder stays above its matching file", []any{"j", "l", "/", "in.m"}, []string{"docs/", "in.md"}, []string{"story.md"}, nil},
		{"a new filter starts empty", []any{"/", "st", keyEnter, "/"}, []string{"filter: _", "notes.txt"}, nil, nil},
		{"arrows move through the filtered rows", []any{"/", "no", keyDown, keyEnter, keyEnter}, nil, nil, []string{"notes.txt"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, e := newExplorerRig(t, findFiles)
			e = e.keys(t, tc.keys...)
			for _, w := range tc.want {
				if !has(e, w) {
					t.Errorf("screen lacks %q:\n%s", w, e.screen())
				}
			}
			for _, a := range tc.absent {
				if has(e, a) {
					t.Errorf("screen has %q:\n%s", a, e.screen())
				}
			}
			if strings.Join(r.done, ",") != strings.Join(tc.wantDone, ",") {
				t.Errorf("finished with %q, want %q\n%s", r.done, tc.wantDone, e.screen())
			}
		})
	}
}

func TestExplorerFind(t *testing.T) {
	tests := []struct {
		name     string
		keys     []any
		want     []string
		absent   []string
		wantDone []string
	}{
		{"asks for a name", []any{"f"}, []string{"find: _", "type to find"}, []string{"notes.txt"}, nil},
		{"lists matches across the tree, best first", []any{"f", "story"}, []string{"find: story_", "story.md", "archive/old-story.md"}, []string{"node_modules", "notes.txt"}, nil},
		{"enter opens the best match", []any{"f", "story", keyEnter}, nil, nil, []string{"story.md"}},
		{"down then enter opens the next", []any{"f", "story", keyDown, keyEnter}, nil, nil, []string{"old-story.md"}},
		{"up stops at the first", []any{"f", "story", keyUp, keyEnter}, nil, nil, []string{"story.md"}},
		{"a file deep down", []any{"f", "rpl", keyEnter}, nil, nil, []string{"ripple.md"}},
		{"backspace widens the search", []any{"f", "storyx", keyBackspace}, []string{"archive/old-story.md"}, nil, nil},
		{"no match", []any{"f", "qqq"}, []string{"no match"}, []string{"story.md"}, nil},
		{"esc goes back to the tree", []any{"f", "story", keyEsc}, []string{"notes.txt", "show: text"}, []string{"find:"}, nil},
		{"a folder opens the tree there", []any{"f", "deep", keyEnter}, []string{"docs/", "deep/", "ripple.md"}, []string{"find:"}, nil},
		{"q is text while finding", []any{"f", "q"}, []string{"find: q_"}, nil, nil},
		{"j and k are text while finding", []any{"f", "jk"}, []string{"find: jk_"}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, e := newExplorerRig(t, findFiles)
			e = e.keys(t, tc.keys...)
			for _, w := range tc.want {
				if !has(e, w) {
					t.Errorf("screen lacks %q:\n%s", w, e.screen())
				}
			}
			for _, a := range tc.absent {
				if has(e, a) {
					t.Errorf("screen has %q:\n%s", a, e.screen())
				}
			}
			if strings.Join(r.done, ",") != strings.Join(tc.wantDone, ",") {
				t.Errorf("finished with %q, want %q\n%s", r.done, tc.wantDone, e.screen())
			}
		})
	}
}

func TestExplorerFindIgnoresAnAnswerToAnOlderQuery(t *testing.T) {
	_, e := newExplorerRig(t, findFiles)
	e = e.keys(t, "f")
	// The program runs the finds in the background, so the answer to "st"
	// can come after the answer to "sto". Only "st" finds notes.txt.
	var late tea.Cmd
	for _, r := range "sto" {
		m, cmd := e.Update(press(r))
		e = m.(Explorer)
		if r == 't' {
			late = cmd
		} else {
			e = e.settle(t, cmd)
		}
	}
	e = e.settle(t, late)
	if !has(e, "find: sto_", "story.md") || has(e, "notes.txt") {
		t.Errorf("an old answer replaced the new one:\n%s", e.screen())
	}
}

func TestExplorerRecents(t *testing.T) {
	setup := func(t *testing.T) (*explorerRig, Explorer) {
		r, e := newExplorerRig(t, findFiles)
		for _, f := range []string{"notes.txt", "docs/in.md", "story.md"} {
			if err := r.store.AddRecent(filepath.Join(r.root, f)); err != nil {
				t.Fatal(err)
			}
		}
		return r, e
	}
	tests := []struct {
		name     string
		keys     []any
		want     []string
		absent   []string
		wantDone []string
	}{
		{"r lists the last documents, newest first", []any{"r"}, []string{"recent documents", "> story.md"}, []string{"show: text"}, nil},
		{"enter opens the newest", []any{"r", keyEnter}, nil, nil, []string{"story.md"}},
		{"down moves to an older one", []any{"r", "j", "j", keyEnter}, nil, nil, []string{"notes.txt"}},
		{"arrows move too", []any{"r", keyDown, keyEnter}, nil, nil, []string{"in.md"}},
		{"j stops at the last", []any{"r", "jjjjj", keyEnter}, nil, nil, []string{"notes.txt"}},
		{"r again is back to the tree", []any{"r", "r"}, []string{"show: text", "notes.txt"}, []string{"recent documents"}, nil},
		{"esc is back to the tree", []any{"r", keyEsc}, []string{"show: text"}, []string{"recent documents"}, nil},
		{"q quits", []any{"r", "q"}, nil, nil, []string{""}},
		{"a folder is shown with the file", []any{"r"}, []string{"docs/in.md"}, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, e := setup(t)
			e = e.keys(t, tc.keys...)
			for _, w := range tc.want {
				if !has(e, w) {
					t.Errorf("screen lacks %q:\n%s", w, e.screen())
				}
			}
			for _, a := range tc.absent {
				if has(e, a) {
					t.Errorf("screen has %q:\n%s", a, e.screen())
				}
			}
			if strings.Join(r.done, ",") != strings.Join(tc.wantDone, ",") {
				t.Errorf("finished with %q, want %q\n%s", r.done, tc.wantDone, e.screen())
			}
		})
	}
}

func TestExplorerRecentsWithNoneOpened(t *testing.T) {
	_, e := newExplorerRig(t, findFiles)
	e = e.keys(t, "r", keyEnter, "j")
	if !has(e, "no recent documents") {
		t.Errorf("an empty list says nothing:\n%s", e.screen())
	}
}

func TestExplorerRecentsAreFreshOnEachOpen(t *testing.T) {
	r, e := newExplorerRig(t, findFiles)
	e = e.keys(t, "r", "r")
	if err := r.store.AddRecent(filepath.Join(r.root, "story.md")); err != nil {
		t.Fatal(err)
	}
	if e = e.keys(t, "r"); !has(e, "story.md") {
		t.Errorf("the list was kept from before:\n%s", e.screen())
	}
}

func TestExplorerModesFitThePlainScreen(t *testing.T) {
	r, _ := newExplorerRig(t, findFiles)
	if err := r.store.AddRecent(filepath.Join(r.root, "story.md")); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{50, 10}, {20, 4}, {10, 2}, {5, 1}, {1, 1}} {
		for _, in := range [][]any{{"/", "st"}, {"f", "story"}, {"r"}, {"f", "zzz"}} {
			s := r.explorer(t).size(t, size[0], size[1]).keys(t, in...)
			out := s.screen()
			if strings.Contains(out, "\x1b") {
				t.Errorf("%v %v: escape codes in the plain screen", size, in)
			}
			ls := strings.Split(out, "\n")
			if len(ls) > size[1] {
				t.Errorf("%v %v: %d lines", size, in, len(ls))
			}
			for _, l := range ls {
				if cellWidth(l) > size[0] {
					t.Errorf("%v %v: line %q is wider than the screen", size, in, l)
				}
			}
		}
	}
}

func TestExplorerFindStopsWhenTheQueryChanges(t *testing.T) {
	_, e := newExplorerRig(t, findFiles)
	e = e.keys(t, "f")
	m, old := e.Update(press('s'))
	m, _ = m.(Explorer).Update(press('t'))
	found, ok := old().(explorerFoundMsg)
	if !ok || len(found.Matches) != 0 {
		t.Errorf("the search for the old query went on: %#v", found)
	}
	_ = m
}

func TestExplorerFindSaysWhenItListsOnlyTheBest(t *testing.T) {
	files := map[string]string{}
	for i := range explorer.MaxFindResults + 5 {
		files[fmt.Sprintf("a%03d.md", i)] = "words"
	}
	_, e := newExplorerRig(t, files)
	if e = e.keys(t, "f", "a"); !has(e, "only the best 200") {
		t.Errorf("no hint that the list is cut:\n%s", e.screen())
	}
	if e = e.keys(t, "0", "0", "1"); has(e, "only the best") {
		t.Errorf("the hint stayed for a short list:\n%s", e.screen())
	}
}

func TestExplorerFromTheReaderEscClearsTheFilterBeforeGoingBack(t *testing.T) {
	r := &explorerRig{withBack: true, root: t.TempDir(), store: &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}}
	for name, text := range findFiles {
		p := filepath.Join(r.root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	e := r.explorer(t).keys(t, "/", "st", keyEnter, keyEsc)
	if r.back != 0 || has(e, "filter:") {
		t.Errorf("went back %d times, screen:\n%s", r.back, e.screen())
	}
	e.keys(t, keyEsc)
	if r.back != 1 {
		t.Errorf("a second esc went back %d times, want 1", r.back)
	}
	e = r.explorer(t).keys(t, "f", "q")
	if r.back != 1 || !has(e, "find: q_") {
		t.Errorf("q while finding is text: went back %d times\n%s", r.back, e.screen())
	}
}
