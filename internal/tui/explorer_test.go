package tui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/state"
)

type explorerRig struct {
	root     string
	store    *state.Store
	opened   []string // what the system viewer was asked to open
	done     []string // what the explorer finished with; "" is a quit
	back     int      // how many times it went back to the reader; set withBack
	withBack bool
}

func newExplorerRig(t *testing.T, files map[string]string) (*explorerRig, Explorer) {
	t.Helper()
	r := &explorerRig{root: t.TempDir(), store: &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}}
	for name, text := range files {
		p := filepath.Join(r.root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return r, r.explorer(t)
}

func (r *explorerRig) explorer(t *testing.T) Explorer {
	t.Helper()
	var back func() tea.Cmd
	if r.withBack {
		back = func() tea.Cmd { r.back++; return nil }
	}
	e := NewExplorer(ExplorerOptions{
		Back:  back,
		Root:  r.root,
		Tree:  explorer.New(os.DirFS(r.root), explorer.ShowText),
		Store: r.store,
		Opener: func(path string) *exec.Cmd {
			r.opened = append(r.opened, filepath.Base(path))
			return exec.Command("true")
		},
		Done: func(path string) tea.Cmd {
			if path != "" {
				path = filepath.Base(path)
			}
			r.done = append(r.done, path)
			return nil
		},
	})
	return e.settle(t, e.Init()).size(t, 50, 10)
}

// settle runs cmd and feeds what comes back to the explorer, as the program would.
func (e Explorer) settle(t *testing.T, cmd tea.Cmd) Explorer {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		var next tea.Cmd
		switch msg := c().(type) {
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			var m tea.Model
			m, next = e.Update(msg)
			e = m.(Explorer)
		}
		queue = append(queue, next)
	}
	return e
}

func (e Explorer) key(t *testing.T, keys ...string) Explorer {
	t.Helper()
	for _, k := range keys {
		if name, ok := strings.CutPrefix(k, "->"); ok {
			// move the cursor to a row by name, as a user would by looking
			for r, _ := e.tree.Selected(); r.Name != name; r, _ = e.tree.Selected() {
				if cur := e.tree.Cursor(); cur == len(e.tree.Rows())-1 {
					t.Fatalf("no row %q in:\n%s", name, e.screen())
				}
				e = e.key(t, "j")
			}
			continue
		}
		var msg tea.KeyPressMsg
		switch k {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "ctrl+c":
			msg = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		default:
			msg = press([]rune(k)[0])
		}
		m, cmd := e.Update(msg)
		e = m.(Explorer).settle(t, cmd)
	}
	return e
}

func (e Explorer) size(t *testing.T, w, h int) Explorer {
	t.Helper()
	next, cmd := e.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Explorer).settle(t, cmd)
}

func (e Explorer) screen() string { return e.Render() }

var explorerFiles = map[string]string{
	"story.md":   "# Story\n\n" + strings.Repeat("word ", 99),
	"notes.txt":  strings.Repeat("word ", 50),
	"data.json":  `{"a": 1}`,
	"one.txt":    "single",
	"photo.bin":  "ab\x00cd",
	"empty.txt":  "",
	"blank.txt":  "  \n\n",
	"docs/in.md": "just four words here",
}

func TestExplorerListsFilesWithWordsAndProgress(t *testing.T) {
	r, _ := newExplorerRig(t, explorerFiles)
	if err := r.store.Save(filepath.Join(r.root, "story.md"), state.Resume{Pos: 50}); err != nil {
		t.Fatal(err)
	}
	if err := r.store.Save(filepath.Join(r.root, "notes.txt"), state.Resume{Pos: 50}); err != nil {
		t.Fatal(err)
	}
	e := r.explorer(t)
	screen := e.screen()
	line := func(name string) string {
		for _, l := range strings.Split(screen, "\n") {
			if strings.Contains(l, name) {
				return l
			}
		}
		t.Fatalf("no row for %s in:\n%s", name, screen)
		return ""
	}
	for _, c := range []struct{ name, want string }{
		{"story.md", "100 words"},
		{"story.md", "50%"},
		{"notes.txt", "50 words"},
		{"notes.txt", "done"},
		{"data.json", "2 words"},
		{"empty.txt", "0 words"},
		{"blank.txt", "0 words"},
		{"one.txt", "1 word"},
		{"docs/", ""},
	} {
		if l := line(c.name); !strings.Contains(l, c.want) {
			t.Errorf("row %q lacks %q", l, c.want)
		}
	}
	if strings.Contains(screen, "photo.bin") {
		t.Errorf("a binary file shows in the default state:\n%s", screen)
	}
}

func TestExplorerCyclesTheShowStates(t *testing.T) {
	tests := []struct {
		presses       int
		state         string
		binary, noTxt bool // whether photo.bin shows, and whether notes.txt is hidden
	}{
		{0, "show: text", false, false},
		{1, "show: all", true, false},
		{2, "show: supported", false, true},
		{3, "show: text", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.state, func(t *testing.T) {
			_, cur := newExplorerRig(t, explorerFiles)
			for i := 0; i < tt.presses; i++ {
				cur = cur.key(t, "a")
			}
			s := cur.screen()
			if !strings.Contains(s, tt.state) {
				t.Errorf("no %q in:\n%s", tt.state, s)
			}
			if got := strings.Contains(s, "photo.bin"); got != tt.binary {
				t.Errorf("photo.bin shown = %v, want %v", got, tt.binary)
			}
			if got := !strings.Contains(s, "notes.txt"); got != tt.noTxt {
				t.Errorf("notes.txt hidden = %v, want %v", got, tt.noTxt)
			}
		})
	}
}

func TestExplorerOpening(t *testing.T) {
	tests := []struct {
		name       string
		keys       []string
		wantDone   []string
		wantViewer []string
		wantScreen string
	}{
		{"markdown opens in the reader", []string{"->story.md", "enter"}, []string{"story.md"}, nil, ""},
		{"text opens in the reader", []string{"->data.json", "enter"}, []string{"data.json"}, nil, ""},
		{"a directory opens in place", []string{"enter"}, nil, nil, "in.md"},
		{"a binary file goes to the system viewer", []string{"a", "->photo.bin", "enter"}, nil, []string{"photo.bin"}, ""},
		{"q quits", []string{"q"}, []string{""}, nil, ""},
		{"ctrl+c quits", []string{"ctrl+c"}, []string{""}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, e := newExplorerRig(t, explorerFiles)
			e = e.key(t, tt.keys...)
			if strings.Join(r.done, ",") != strings.Join(tt.wantDone, ",") {
				t.Errorf("finished with %q, want %q\n%s", r.done, tt.wantDone, e.screen())
			}
			if strings.Join(r.opened, ",") != strings.Join(tt.wantViewer, ",") {
				t.Errorf("viewer opened %q, want %q\n%s", r.opened, tt.wantViewer, e.screen())
			}
			if !strings.Contains(e.screen(), tt.wantScreen) {
				t.Errorf("screen lacks %q:\n%s", tt.wantScreen, e.screen())
			}
		})
	}
}

func TestExplorerWithoutASystemViewer(t *testing.T) {
	r, _ := newExplorerRig(t, explorerFiles)
	e := NewExplorer(ExplorerOptions{Root: r.root, Tree: explorer.New(os.DirFS(r.root), explorer.ShowText), Store: r.store})
	e = e.settle(t, e.Init()).size(t, 50, 10).key(t, "a", "->photo.bin", "enter")
	if s := e.screen(); !strings.Contains(s, "no system viewer") {
		t.Errorf("no message about the missing viewer:\n%s", s)
	}
}

func TestExplorerFolding(t *testing.T) {
	_, e := newExplorerRig(t, explorerFiles)
	e = e.key(t, "l")
	if !strings.Contains(e.screen(), "in.md") {
		t.Fatalf("l did not open docs:\n%s", e.screen())
	}
	e = e.key(t, "j", "h")
	if r := e.screen(); !strings.Contains(r, "> docs/") {
		t.Errorf("h on a file did not go up to docs:\n%s", r)
	}
	e = e.key(t, "h")
	if strings.Contains(e.screen(), "in.md") {
		t.Errorf("h did not close docs:\n%s", e.screen())
	}
}

func TestExplorerFitsTheScreen(t *testing.T) {
	_, e := newExplorerRig(t, explorerFiles)
	for _, size := range [][2]int{{50, 10}, {20, 4}, {10, 2}, {5, 1}, {1, 1}} {
		lines := strings.Split(e.size(t, size[0], size[1]).screen(), "\n")
		if len(lines) != size[1] {
			t.Errorf("%dx%d: %d lines", size[0], size[1], len(lines))
		}
		for _, l := range lines {
			if w := cellWidth(l); w > size[0] {
				t.Errorf("%dx%d: line %q is %d cells", size[0], size[1], l, w)
			}
		}
	}
}

func TestExplorerScrollsToTheCursor(t *testing.T) {
	files := map[string]string{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		files[n+".txt"] = "word"
	}
	_, e := newExplorerRig(t, files)
	e = e.size(t, 40, 5).key(t, "G")
	if s := e.screen(); !strings.Contains(s, "> h.txt") || strings.Contains(s, "a.txt") {
		t.Errorf("G did not scroll to the last file:\n%s", s)
	}
	e = e.key(t, "g")
	if s := e.screen(); !strings.Contains(s, "> a.txt") {
		t.Errorf("g did not go back to the first:\n%s", s)
	}
}

func TestExplorerEmptyDirectory(t *testing.T) {
	_, e := newExplorerRig(t, nil)
	if s := e.screen(); !strings.Contains(s, "nothing to show") {
		t.Errorf("an empty directory says nothing:\n%s", s)
	}
	e.key(t, "j", "l", "h", "enter", "a") // none of these may fail
}

func TestExplorerPlainAndColor(t *testing.T) {
	r, plain := newExplorerRig(t, explorerFiles)
	if strings.Contains(plain.screen(), "\x1b") {
		t.Error("the plain explorer has escape codes")
	}
	colored := NewExplorer(ExplorerOptions{Root: r.root, Tree: explorer.New(os.DirFS(r.root), explorer.ShowText), Store: r.store, Color: true})
	colored = colored.settle(t, colored.Init()).size(t, 50, 10)
	if !strings.Contains(colored.screen(), "\x1b") {
		t.Error("the colored explorer has no escape codes")
	}
}

func TestExplorerColoredCursorRowKeepsItsCounts(t *testing.T) {
	r, _ := newExplorerRig(t, explorerFiles)
	e := NewExplorer(ExplorerOptions{Root: r.root, Tree: explorer.New(os.DirFS(r.root), explorer.ShowText), Store: r.store, Color: true})
	e = e.settle(t, e.Init()).size(t, 60, 8).key(t, "->notes.txt")
	var row string
	for _, l := range strings.Split(e.screen(), "\n") {
		if strings.Contains(l, "notes.txt") {
			row = l
		}
	}
	if !strings.HasSuffix(row, "\x1b[m") {
		t.Errorf("the cursor row is not closed with a reset: %q", row)
	}
	if plain := ansi.Strip(row); !strings.Contains(plain, "50 words") || cellWidth(plain) != 60 {
		t.Errorf("cursor row is %q (%d cells)", plain, cellWidth(plain))
	}
}

func TestExplorerShowsTheWholeTreeWhenItStartsOnALowRow(t *testing.T) {
	files := map[string]string{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		files[n+".txt"] = "word"
	}
	r, _ := newExplorerRig(t, files)
	tree := explorer.New(os.DirFS(r.root), explorer.ShowText)
	tree.Move(100) // a tree kept from an earlier visit, cursor on the last row
	e := NewExplorer(ExplorerOptions{Root: r.root, Tree: tree, Store: r.store})
	// Messages can come before the size does.
	next, _ := e.Update(tea.KeyboardEnhancementsMsg{})
	e = next.(Explorer).size(t, 40, 12)
	s := e.screen()
	for _, name := range []string{"a.txt", "d.txt", "> h.txt"} {
		if !strings.Contains(s, name) {
			t.Errorf("screen lacks %q:\n%s", name, s)
		}
	}
	e = e.size(t, 40, 30) // growing leaves no blank rows above the list's end
	if s := e.screen(); !strings.Contains(s, "a.txt") {
		t.Errorf("after growing the first row is gone:\n%s", s)
	}
}

func TestExplorerOpenedFromTheReaderGoesBackInsteadOfQuitting(t *testing.T) {
	tests := []struct {
		name     string
		withBack bool
		keys     []string
		wantBack int
		wantDone []string
	}{
		{"esc goes back", true, []string{"esc"}, 1, nil},
		{"q goes back", true, []string{"q"}, 1, nil},
		{"ctrl+c goes back", true, []string{"ctrl+c"}, 1, nil},
		{"a file is still read", true, []string{"->story.md", "enter"}, 0, []string{"story.md"}},
		{"bare explorer quits on q", false, []string{"q"}, 0, []string{""}},
		{"bare explorer ignores esc", false, []string{"esc"}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &explorerRig{withBack: tt.withBack, root: t.TempDir(), store: &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}}
			for name, text := range explorerFiles {
				p := filepath.Join(r.root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			e := r.explorer(t)
			if hint := strings.Contains(e.screen(), "q back"); hint != tt.withBack {
				t.Errorf("footer says back: %v, want %v:\n%s", hint, tt.withBack, e.screen())
			}
			e.key(t, tt.keys...)
			if r.back != tt.wantBack || strings.Join(r.done, ",") != strings.Join(tt.wantDone, ",") {
				t.Errorf("went back %d times and finished with %q, want %d and %q", r.back, r.done, tt.wantBack, tt.wantDone)
			}
		})
	}
}
