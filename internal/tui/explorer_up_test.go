package tui

import (
	tea "charm.land/bubbletea/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/explorer"
	"github.com/charlesrobsampson/osmo/internal/state"
)

// upRig is a tree two folders deep: parent/{sub/{in.md,deep/d.md},sibling/s.md,top.md}.
type upRig struct {
	parent string
	sub    string
	store  *state.Store
	back   int
}

func newUpRig(t *testing.T) *upRig {
	t.Helper()
	r := &upRig{parent: t.TempDir(), store: &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}}
	r.sub = filepath.Join(r.parent, "sub")
	for name, text := range map[string]string{
		"sub/in.md": "one two three", "sub/deep/d.md": "deep words", "sibling/s.md": "sib",
		"top.md": "top", "sub/same.md": "sub same", "same.md": "parent same here now",
	} {
		p := filepath.Join(r.parent, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *upRig) explorer(t *testing.T, root string, openDir func(string) (fs.FS, error), withBack bool) Explorer {
	t.Helper()
	opts := ExplorerOptions{
		Root:    root,
		Tree:    explorer.New(os.DirFS(root), explorer.ShowText),
		Store:   r.store,
		OpenDir: openDir,
	}
	if withBack {
		opts.Back = func() tea.Cmd { r.back++; return nil }
	}
	return NewExplorer(opts).size(t, 200, 14)
}

func realDirs(dir string) (fs.FS, error) {
	if _, err := os.ReadDir(dir); err != nil {
		return nil, err
	}
	return os.DirFS(dir), nil
}

func TestExplorerGoesUpWithH(t *testing.T) {
	r := newUpRig(t)
	for _, k := range []string{"h", "left"} {
		e := r.explorer(t, r.sub, realDirs, false).key(t, k)
		s := e.screen()
		for _, want := range []string{r.parent, "> sub/", "    deep/", "in.md", "sibling/", "top.md"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: screen lacks %q:\n%s", k, want, s)
			}
		}
		if got := e.key(t, "l"); !strings.Contains(got.screen(), ">   deep/") {
			t.Errorf("%s then l does not go back into the old root:\n%s", k, got.screen())
		}
	}
}

func TestExplorerHStillFoldsAndClimbsInsideTheTree(t *testing.T) {
	r := newUpRig(t)
	e := r.explorer(t, r.sub, realDirs, false)
	e = e.key(t, "l", "l", "h") // open deep, step into it, climb back out
	if s := e.screen(); !strings.Contains(s, "> deep/") || !strings.Contains(s, r.sub) {
		t.Errorf("h on a nested row should climb to its folder, in the same root:\n%s", s)
	}
	e = e.key(t, "h")
	if s := e.screen(); strings.Contains(s, "d.md") || !strings.Contains(s, r.sub) {
		t.Errorf("h on an open folder should fold it and stay:\n%s", s)
	}
	if s := e.key(t, "h").screen(); !strings.Contains(s, r.parent) {
		t.Errorf("h on a closed top-level row should go up:\n%s", s)
	}
}

func TestExplorerParentRow(t *testing.T) {
	r := newUpRig(t)
	fresh := func() Explorer { return r.explorer(t, r.sub, realDirs, false).key(t, "g") }
	e := fresh()
	if s := e.screen(); !strings.Contains(s, "> ../") {
		t.Fatalf("no .. row first:\n%s", s)
	}
	up := fresh().key(t, "enter")
	if s := up.screen(); !strings.Contains(s, r.parent) || !strings.Contains(s, "> sub/") {
		t.Errorf("enter on .. did not go up:\n%s", s)
	}
	if s := fresh().key(t, "l").screen(); !strings.Contains(s, "> ../") {
		t.Errorf("l on .. should not do anything:\n%s", s)
	}
	if s := fresh().key(t, "h").screen(); !strings.Contains(s, r.parent) {
		t.Errorf("h on .. should go up:\n%s", s)
	}
	filtered := fresh().key(t, "/", "zzz", "enter")
	if s := filtered.screen(); !strings.Contains(s, "../") {
		t.Errorf(".. row hidden by a filter:\n%s", s)
	}
}

func TestExplorerAtTheFilesystemRootCannotGoUp(t *testing.T) {
	r := newUpRig(t)
	asked := 0
	fsys := os.DirFS(r.parent)
	e := NewExplorer(ExplorerOptions{
		Root: string(filepath.Separator), Tree: explorer.New(fsys, explorer.ShowText), Store: r.store,
		OpenDir: func(string) (fs.FS, error) { asked++; return fsys, nil },
	}).size(t, 200, 14)
	e = e.key(t, "h", "left")
	if s := e.screen(); strings.Contains(s, "..") || asked != 0 {
		t.Errorf("went up from the root (asked %d):\n%s", asked, s)
	}
}

func TestExplorerUnreadableParentStaysPut(t *testing.T) {
	r := newUpRig(t)
	deny := func(string) (fs.FS, error) { return nil, errors.New("permission denied") }
	e := r.explorer(t, r.sub, deny, false)
	e = e.key(t, "j", "h")
	s := e.screen()
	if !strings.Contains(s, "cannot go up: permission denied") || !strings.Contains(s, r.sub) {
		t.Errorf("no error, or the root moved:\n%s", s)
	}
	if !strings.Contains(s, "> in.md") || !strings.Contains(s, "deep/") {
		t.Errorf("rows or cursor changed:\n%s", s)
	}
}

func TestExplorerWithoutOpenDirDoesNotGoUp(t *testing.T) {
	r := newUpRig(t)
	e := r.explorer(t, r.sub, nil, false)
	s := e.key(t, "h").screen()
	if strings.Contains(s, "..") || !strings.Contains(s, "deep/") || strings.Contains(s, "top.md") {
		t.Errorf("went up without a way to:\n%s", s)
	}
}

func TestExplorerGoingUpKeepsShowFilterAndRecents(t *testing.T) {
	r := newUpRig(t)
	if err := r.store.AddRecent(filepath.Join(r.sub, "in.md")); err != nil {
		t.Fatal(err)
	}
	e := r.explorer(t, r.sub, realDirs, false).key(t, "a", "/", "s", "enter", "h")
	s := e.screen()
	if !strings.Contains(s, "show: all") || !strings.Contains(s, "filter: s") || !strings.Contains(s, r.parent) {
		t.Errorf("show, filter or root lost:\n%s", s)
	}
	if strings.Contains(s, "top.md") {
		t.Errorf("filter not applied after the move:\n%s", s)
	}
	if s := e.key(t, "esc", "r").screen(); !strings.Contains(s, "sub/in.md") {
		t.Errorf("recents not shown relative to the new root:\n%s", s)
	}
}

func TestExplorerCountsStayWithTheirFileAfterGoingUp(t *testing.T) {
	r := newUpRig(t)
	e := r.explorer(t, r.sub, realDirs, false)
	if s := e.screen(); !strings.Contains(s, "same.md") || !strings.Contains(s, "2 words") {
		t.Fatalf("before:\n%s", s)
	}
	e = e.key(t, "h")
	var parentLine, subLine string
	for _, l := range strings.Split(e.screen(), "\n") {
		switch {
		case strings.Contains(l, "same.md") && strings.HasPrefix(l, "    "):
			subLine = l
		case strings.Contains(l, "same.md"):
			parentLine = l
		}
	}
	if !strings.Contains(subLine, "2 words") || !strings.Contains(parentLine, "4 words") {
		t.Errorf("counts mixed up:\nsub: %q\nparent: %q", subLine, parentLine)
	}
}

func TestExplorerOpenedFromTheReaderGoesBackAfterGoingUp(t *testing.T) {
	r := newUpRig(t)
	e := r.explorer(t, r.sub, realDirs, true).key(t, "h", "h", "h", "esc")
	if r.back != 1 {
		t.Errorf("went back %d times, want 1", r.back)
	}
	if !strings.Contains(e.screen(), filepath.Dir(r.parent)) {
		t.Errorf("did not go up twice:\n%s", e.screen())
	}
}

func TestExplorerCountInFlightAcrossAMoveStaysWithItsFile(t *testing.T) {
	r := newUpRig(t)
	e := NewExplorer(ExplorerOptions{
		Root: r.sub, Tree: explorer.New(os.DirFS(r.sub), explorer.ShowText), Store: r.store, OpenDir: realDirs,
	})
	m, pending := e.Update(tea.WindowSizeMsg{Width: 200, Height: 14}) // counts asked, not yet made
	m, after := m.(Explorer).Update(press('h'))
	e = m.(Explorer)
	e = e.settle(t, tea.Batch(pending, after))
	for _, l := range strings.Split(e.screen(), "\n") {
		if strings.Contains(l, "same.md") && strings.HasPrefix(l, "    ") && !strings.Contains(l, "2 words") {
			t.Errorf("sub/same.md has the wrong count: %q", l)
		}
		if strings.Contains(l, "same.md") && !strings.HasPrefix(l, "    ") && !strings.Contains(l, "4 words") {
			t.Errorf("same.md has the wrong count: %q", l)
		}
	}
}
