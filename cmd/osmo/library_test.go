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

// folderOf makes a folder holding the given files (name -> text).
func folderOf(t *testing.T, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("some words here"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type libraryRun struct {
	f      *fakeEnv
	code   int
	stdout string
	stderr string
}

// runLibrary runs osmo with a config file holding cfg and the current directory cwd.
func runLibrary(t *testing.T, cfg, cwd string, args ...string) libraryRun {
	t.Helper()
	xdg := t.TempDir()
	if cfg != "" {
		file := filepath.Join(xdg, "osmo", "config.json")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1", "XDG_CONFIG_HOME": xdg}, true)
	f.env.getwd = func() (string, error) { return cwd, nil }
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	var out, errb bytes.Buffer
	r := libraryRun{f: f}
	r.code = runWith(args, &out, &errb, f.env)
	r.stdout, r.stderr = out.String(), errb.String()
	return r
}

func (r libraryRun) listing(t *testing.T) string {
	t.Helper()
	if _, ok := r.f.started.(tui.Explorer); !ok {
		t.Fatalf("started %T, want the explorer: code %d, stderr %q", r.f.started, r.code, r.stderr)
	}
	_, v := screen(t, r.f.started)
	return v
}

func TestFolderRootsTheExplorer(t *testing.T) {
	cwd, folder := folderOf(t, "cwd.md"), folderOf(t, "there.md")
	r := runLibrary(t, "", cwd, folder)
	v := r.listing(t)
	if !strings.Contains(v, "there.md") || strings.Contains(v, "cwd.md") {
		t.Errorf("want the folder's files and not the current directory's:\n%s", v)
	}
	if r.code != 0 || r.f.runs != 1 {
		t.Errorf("code %d, %d runs", r.code, r.f.runs)
	}
}

func TestRelativeFolder(t *testing.T) {
	parent := t.TempDir()
	if err := os.Mkdir(filepath.Join(parent, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "sub", "a.md"), []byte("one two"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	f := newFakeEnv(nil, true)
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	calls := 0
	f.env.start = func(m tea.Model, _ io.Reader) error {
		calls++
		if calls == 1 {
			screen(t, m, enter)
		}
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{"sub"}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if last, ok := f.env.store.Last(); !ok || !filepath.IsAbs(last) || filepath.Base(last) != "a.md" {
		t.Errorf("the reader was given %q, want an absolute path to a.md", last)
	}
}

func TestLibraryFlagBeatsTheWorkingDirectory(t *testing.T) {
	cwd, lib := folderOf(t, "here.md"), folderOf(t, "shelf.md")
	cfg := `{"library": "` + filepath.ToSlash(lib) + `"}`
	for _, flag := range []string{"-L", "--library"} {
		t.Run(flag, func(t *testing.T) {
			v := runLibrary(t, cfg, cwd, flag).listing(t)
			if !strings.Contains(v, "shelf.md") || strings.Contains(v, "here.md") {
				t.Errorf("want the library and not the current directory:\n%s", v)
			}
		})
	}
}

func TestLibrarySettingAloneChangesNothing(t *testing.T) {
	cwd, lib := folderOf(t, "here.md"), folderOf(t, "shelf.md")
	v := runLibrary(t, `{"library": "`+filepath.ToSlash(lib)+`"}`, cwd).listing(t)
	if !strings.Contains(v, "here.md") || strings.Contains(v, "shelf.md") {
		t.Errorf("bare osmo must list the current directory:\n%s", v)
	}
}

func TestLibraryHomeIsExpanded(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "books"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "books", "novel.md"), []byte("words"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, lib := range []string{"~/books", "~"} {
		t.Run(lib, func(t *testing.T) {
			xdg := t.TempDir()
			if err := os.MkdirAll(filepath.Join(xdg, "osmo"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(xdg, "osmo", "config.json"), []byte(`{"library": "`+lib+`"}`), 0o644); err != nil {
				t.Fatal(err)
			}
			f := newFakeEnv(map[string]string{"XDG_CONFIG_HOME": xdg}, true)
			f.env.home = func() (string, error) { return home, nil }
			var out, errb bytes.Buffer
			if code := runWith([]string{"-L"}, &out, &errb, f.env); code != 0 {
				t.Fatalf("code %d, stderr %q", code, errb.String())
			}
			_, v := screen(t, f.started)
			want := map[string]string{"~/books": "novel.md", "~": "books/"}[lib]
			if !strings.Contains(v, want) {
				t.Errorf("screen lacks %q:\n%s", want, v)
			}
		})
	}
}

func TestLibraryFailures(t *testing.T) {
	file := write(t, "a.md", "x")
	tests := []struct {
		name    string
		cfg     string
		args    []string
		code    int
		wantErr string
	}{
		{"no library set", "", []string{"-L"}, 1, `set "library"`},
		{"library missing", `{"library": "/no/such/folder"}`, []string{"-L"}, 1, "/no/such/folder"},
		{"library is a file", `{"library": "` + filepath.ToSlash(file) + `"}`, []string{"-L"}, 1, "not a folder"},
		{"library needs a text", `{"library": 3}`, []string{"-L"}, 1, "library: want text"},
		{"with a path", "", []string{"-L", file}, 1, "cannot be combined"},
		{"with -c", "", []string{"-L", "-c"}, 1, "cannot be combined"},
		{"config off", "", []string{"--no-config", "-L"}, 1, `set "library"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := runLibrary(t, tc.cfg, folderOf(t), tc.args...)
			if r.code != tc.code || !strings.Contains(r.stderr, "osmo:") || !strings.Contains(r.stderr, tc.wantErr) || r.f.runs != 0 {
				t.Errorf("code %d (want %d), runs %d, stderr %q (want %q)", r.code, tc.code, r.f.runs, r.stderr, tc.wantErr)
			}
		})
	}
}

func TestFolderNeedsATerminal(t *testing.T) {
	for _, args := range [][]string{{folderOf(t, "a.md")}, {"-L"}} {
		f := newFakeEnv(nil, false)
		var out, errb bytes.Buffer
		if code := runWith(args, &out, &errb, f.env); code != 1 || !strings.Contains(errb.String(), "terminal") || f.runs != 0 {
			t.Errorf("%v: code %d, runs %d, stderr %q", args, code, f.runs, errb.String())
		}
	}
}

// A folder that cannot be read is a clear error and nothing starts, as a
// file that cannot be read always was.
func TestUnreadableFolder(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads every folder")
	}
	dir := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	r := runLibrary(t, "", folderOf(t), dir)
	if r.code != 1 || !strings.Contains(r.stderr, "osmo: cannot list") || r.f.runs != 0 {
		t.Errorf("code %d, runs %d, stderr %q", r.code, r.f.runs, r.stderr)
	}
}

func TestFolderAndFileFlagsStillParse(t *testing.T) {
	f := newFakeEnv(nil, true)
	var out, errb bytes.Buffer
	if code := runWith([]string{"-L", "--layout"}, &out, &errb, f.env); code != 2 {
		t.Errorf("code %d, want 2 for a flag missing its value", code)
	}
	if code := runWith([]string{"-l", "x"}, &out, &errb, f.env); code != 2 {
		t.Errorf("code %d: -l must stay unknown, -L is the only short flag added", code)
	}
}

func TestOpeningAFileRecordsIt(t *testing.T) {
	dir := folderOf(t, "a.md", "b.md")
	f := newFakeEnv(nil, true)
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	for _, name := range []string{"a.md", "b.md", "a.md"} {
		var out, errb bytes.Buffer
		if code := runWith([]string{filepath.Join(dir, name)}, &out, &errb, f.env); code != 0 {
			t.Fatalf("code %d, stderr %q", code, errb.String())
		}
	}
	var got []string
	for _, p := range f.env.store.Recents() {
		got = append(got, filepath.Base(p))
	}
	if strings.Join(got, ",") != "a.md,b.md" {
		t.Errorf("recents %v, want a.md then b.md", got)
	}
}

func TestPickingInTheExplorerRecordsIt(t *testing.T) {
	dir := explorerDir(t)
	f := newFakeEnv(nil, true)
	f.env.getwd = func() (string, error) { return dir, nil }
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	calls := 0
	f.env.start = func(m tea.Model, _ io.Reader) error {
		calls++
		switch calls {
		case 1:
			screen(t, m, enter) // alpha.md
		case 3:
			screen(t, m, tea.KeyPressMsg{Code: 'r', Text: "r"}, enter) // recents: the newest, alpha.md again
		}
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith(nil, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if got := f.env.store.Recents(); len(got) != 1 || filepath.Base(got[0]) != "alpha.md" {
		t.Errorf("recents %v", got)
	}
	if calls != 5 {
		t.Errorf("%d runs: want explorer, reader, explorer, reader (from recents), explorer", calls)
	}
}

func TestFolderCanGoUpAndReadAFileThere(t *testing.T) {
	parent := t.TempDir()
	sub := filepath.Join(parent, "lib")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for p, text := range map[string]string{filepath.Join(sub, "s.md"): "# Inside", filepath.Join(parent, "p.md"): "# Outside doc"} {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := newFakeEnv(map[string]string{"TERM": "xterm", "NO_COLOR": "1"}, true)
	f.env.getwd = func() (string, error) { return t.TempDir(), nil }
	f.env.store = &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	var seen []tea.Model
	var back string
	h, j := tea.KeyPressMsg{Code: 'h', Text: "h"}, tea.KeyPressMsg{Code: 'j', Text: "j"}
	f.env.start = func(m tea.Model, _ io.Reader) error {
		seen = append(seen, m)
		switch len(seen) {
		case 1:
			screen(t, m, h, j, j, enter) // up, then lib/'s s.md, then p.md
		case 3:
			_, back = screen(t, m)
			screen(t, m, quit)
		}
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{sub}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb.String())
	}
	if len(seen) != 3 {
		t.Fatalf("started %d times, want explorer, reader, explorer", len(seen))
	}
	if _, v := screen(t, seen[1]); !strings.Contains(v, "Outside") {
		t.Errorf("the reader is not on p.md:\n%s", v)
	}
	if !strings.Contains(back, "> p.md") || !strings.Contains(back, "lib/") {
		t.Errorf("the explorer did not come back on the parent folder:\n%s", back)
	}
}
