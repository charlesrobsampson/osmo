package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"pgregory.net/rapid"

	"github.com/charlesrobsampson/osmo/internal/state"
)

var errKeysOut = errors.New("keys ran out with the program still running")

// session runs osmo with one stream of key presses fed to whichever screen is
// up, as a person would, and reports how many were used before it ended.
type session struct {
	dir     string
	keys    []tea.Msg
	used    int
	screens int
	ended   bool
}

// feed drives m with the remaining keys until it quits; it reports whether
// it did.
func (s *session) feed(t *testing.T, m tea.Model) bool {
	t.Helper()
	queue := []tea.Cmd{func() tea.Msg { return tea.WindowSizeMsg{Width: 60, Height: 9} }}
	for {
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			if c == nil {
				continue
			}
			msg := c()
			if _, ok := msg.(tea.QuitMsg); ok {
				return true
			}
			if batch, ok := msg.(tea.BatchMsg); ok {
				queue = append(batch, queue...)
				continue
			}
			var next tea.Cmd
			m, next = m.Update(msg)
			queue = append([]tea.Cmd{next}, queue...)
		}
		if s.used == len(s.keys) {
			return false
		}
		k := s.keys[s.used]
		s.used++
		queue = append(queue, func() tea.Msg { return k })
	}
}

func runSession(t *testing.T, args []string, marks map[rune]string, keys ...tea.Msg) *session {
	t.Helper()
	s := &session{dir: t.TempDir(), keys: keys}
	for name, text := range map[string]string{
		"a.md": "# Alpha\n\nfirst second third fourth fifth sixth\n",
		"b.md": "# Beta\n\nuno dos tres\n",
	} {
		if err := os.WriteFile(filepath.Join(s.dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	for r, file := range marks {
		if err := store.SetGlobal(r, filepath.Join(s.dir, file), 0); err != nil {
			t.Fatal(err)
		}
	}
	xdg := t.TempDir()
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": xdg}, true)
	f.env.store = store
	f.env.getwd = func() (string, error) { return s.dir, nil }
	f.env.start = func(m tea.Model, _ io.Reader) error {
		s.screens++
		if !s.feed(t, m) {
			return errKeysOut
		}
		return nil
	}
	args = slices.Clone(args)
	for i, a := range args {
		switch a {
		case "a.md", "b.md":
			args[i] = filepath.Join(s.dir, a)
		case "DIR":
			args[i] = s.dir
		case "-L":
			cfgFile := filepath.Join(xdg, "osmo", "config.json")
			if err := os.MkdirAll(filepath.Dir(cfgFile), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cfgFile, []byte(`{"library": `+strconv.Quote(s.dir)+`}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	var out, errb bytes.Buffer
	code := runWith(args, &out, &errb, f.env)
	s.ended = code == 0
	return s
}

// leftOver is how many key presses a session did not need.
func (s *session) leftOver() int { return len(s.keys) - s.used }

func TestQuitAfterSwitchingEndsAtOnce(t *testing.T) {
	// The tree has a.md above b.md; j then enter picks b.md, k then enter a.md.
	pickB := []tea.Msg{ch('E'), ch('j'), enter}
	pickA := []tea.Msg{ch('E'), ch('k'), enter}
	cat := func(parts ...[]tea.Msg) []tea.Msg {
		var all []tea.Msg
		for _, p := range parts {
			all = append(all, p...)
		}
		return all
	}
	back := []tea.Msg{ch('E'), esc}
	tests := []struct {
		name string
		args []string
		keys []tea.Msg
	}{
		{"file", []string{"a.md"}, cat(back, back, pickB, back, []tea.Msg{quit})},
		{"file with q back", []string{"a.md"}, cat([]tea.Msg{ch('E'), quit}, []tea.Msg{ch('E'), quit}, pickB, []tea.Msg{ch('E'), quit}, []tea.Msg{quit})},
		{"file with :explore and :Ex", []string{"a.md"}, cat(line("explore"), []tea.Msg{esc}, line("Ex"), []tea.Msg{esc}, []tea.Msg{quit})},
		{"bare", nil, cat([]tea.Msg{enter}, back, pickB, back, pickA, []tea.Msg{quit, quit})},
		{"folder", []string{"DIR"}, cat([]tea.Msg{enter}, back, pickB, back, pickA, []tea.Msg{quit, quit})},
		{"library", []string{"-L"}, cat([]tea.Msg{enter}, back, pickB, back, pickA, []tea.Msg{quit, quit})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := runSession(t, tt.args, nil, tt.keys...)
			if !s.ended || s.leftOver() != 0 {
				t.Errorf("ended %v with %d key presses left over, want the last ones to end it", s.ended, s.leftOver())
			}
		})
	}
}

func TestCapitalMarksDoNotStackEither(t *testing.T) {
	marks := map[rune]string{'A': "a.md", 'B': "b.md"}
	back := []tea.Msg{ch('E'), esc}
	jumpB := []tea.Msg{ch('\''), ch('B')}
	jumpA := []tea.Msg{ch('\''), ch('A')}
	var file, bare []tea.Msg
	for _, p := range [][]tea.Msg{back, jumpB, back, jumpA, back, {quit}} {
		file = append(file, p...)
	}
	bare = append(bare, enter)
	for _, p := range [][]tea.Msg{back, jumpB, back, jumpA, back, {quit, quit}} {
		bare = append(bare, p...)
	}
	for name, run := range map[string]*session{
		"file":    runSession(t, []string{"a.md"}, marks, file...),
		"bare":    runSession(t, nil, marks, bare...),
		"folder":  runSession(t, []string{"DIR"}, marks, bare...),
		"library": runSession(t, []string{"-L"}, marks, bare...),
	} {
		if !run.ended || run.leftOver() != 0 {
			t.Errorf("%s: ended %v with %d key presses left over", name, run.ended, run.leftOver())
		}
	}
}

// trailingQuits is more than any start needs, so how many were used shows
// how many it took.
const trailingQuits = 4

func TestQuitsNeededDoNotGrowWithSwitches(t *testing.T) {
	// rapid reports its own failures on rt; the parent t is only for the
	// temporary folders and fixtures runSession makes.
	outer := t
	starts := []struct {
		name  string
		args  []string
		first []tea.Msg // picks the file the explorer starts on
		want  int
	}{
		{"file", []string{"a.md"}, nil, 1},
		{"bare", nil, []tea.Msg{enter}, 2},
		{"folder", []string{"DIR"}, []tea.Msg{enter}, 2},
		{"library", []string{"-L"}, []tea.Msg{enter}, 2},
	}
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 10).Draw(rt, "switches")
		var keys []tea.Msg
		for range n {
			switch rapid.IntRange(0, 5).Draw(rt, "switch") {
			case 0:
				keys = append(keys, ch('E'), esc)
			case 1:
				keys = append(keys, ch('E'), quit)
			case 2:
				keys = append(keys, ch('E'), ch('j'), enter, ch('E'), ch('k'), enter)
			case 3:
				keys = append(keys, ch('\''), ch('B'), ch('\''), ch('A'))
			case 4:
				keys = append(keys, line("explore")...)
				keys = append(keys, esc)
			case 5:
				keys = append(keys, line("Ex")...)
				keys = append(keys, esc)
			}
		}
		marks := map[rune]string{'A': "a.md", 'B': "b.md"}
		for _, start := range starts {
			k := slices.Concat(start.first, keys, slices.Repeat([]tea.Msg{quit}, trailingQuits))
			s := runSession(outer, start.args, marks, k...)
			if got := trailingQuits - s.leftOver(); !s.ended || got != start.want {
				rt.Fatalf("%s after %d switches: %d quits needed, want %d (ended %v)", start.name, n, got, start.want, s.ended)
			}
		}
	})
}
