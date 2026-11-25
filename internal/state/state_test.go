package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/timing"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	return &Store{Dir: filepath.Join(t.TempDir(), "osmo")}
}

func docFile(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("one two three"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRoundTrip(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if err := s.Save(p, Resume{Pos: 7, WPM: 400}); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(p, 100); got != (Resume{Pos: 7, WPM: 400}) {
		t.Fatalf("got %+v", got)
	}
}

func TestIDsDistinctAndSymlinkStable(t *testing.T) {
	s := newStore(t)
	a, b := docFile(t, "a.md"), docFile(t, "a.md")
	if err := s.Save(a, Resume{Pos: 3, WPM: 300}); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(b, 100); got != (Resume{}) {
		t.Fatalf("other file got %+v", got)
	}
	link := filepath.Join(t.TempDir(), "link.md")
	if err := os.Symlink(a, link); err != nil {
		t.Skip("no symlinks:", err)
	}
	if got := s.Load(link, 100); got.Pos != 3 {
		t.Fatalf("symlink got %+v", got)
	}
}

func TestFailedRenameKeepsOldFile(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if err := s.Save(p, Resume{Pos: 5, WPM: 250}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("killed")
	s.rename = func(string, string) error { return boom }
	if err := s.Save(p, Resume{Pos: 50, WPM: 900}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if got := s.Load(p, 100); got != (Resume{Pos: 5, WPM: 250}) {
		t.Fatalf("old file lost: %+v", got)
	}
	assertNoTemp(t, s)
}

func TestFailedFirstSaveLeavesNothing(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	s.rename = func(string, string) error { return errors.New("killed") }
	if err := s.Save(p, Resume{Pos: 5}); err == nil {
		t.Fatal("want error")
	}
	if got := s.Load(p, 100); got != (Resume{}) {
		t.Fatalf("got %+v", got)
	}
	assertNoTemp(t, s)
}

func assertNoTemp(t *testing.T, s *Store) {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(s.Dir, "resume"))
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestBadFilesFallBackToStart(t *testing.T) {
	cases := map[string]string{
		"empty":     "",
		"truncated": `{"v":1,"pos":4`,
		"garbage":   "\x00\xff\xfe not json",
		"version":   `{"v":2,"pos":4,"wpm":300}`,
		"noversion": `{"pos":4,"wpm":300}`,
		"negative":  `{"v":1,"pos":-4,"wpm":-1}`,
		"wpm":       `{"v":1,"pos":4,"wpm":99999}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			p := docFile(t, "a.md")
			path := s.file(p)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			got := s.Load(p, 100)
			switch name {
			case "wpm":
				if got.Pos != 4 || got.WPM != 0 {
					t.Fatalf("got %+v", got)
				}
			case "negative":
				if got != (Resume{}) {
					t.Fatalf("got %+v", got)
				}
			default:
				if got != (Resume{}) {
					t.Fatalf("got %+v", got)
				}
			}
		})
	}
}

func TestDirectoryInPlaceOfFile(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if err := os.MkdirAll(s.file(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(p, 10); got != (Resume{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestMissingDirAndNoDir(t *testing.T) {
	s := newStore(t)
	if got := s.Load("/no/such/file.md", 10); got != (Resume{}) {
		t.Fatalf("got %+v", got)
	}
	none := &Store{}
	if err := none.Save("x.md", Resume{Pos: 1}); err == nil {
		t.Fatal("want error with no state directory")
	}
	if got := none.Load("x.md", 10); got != (Resume{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestShrunkDocumentClamps(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if err := s.Save(p, Resume{Pos: 90, WPM: 300}); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(p, 40); got.Pos != 40 {
		t.Fatalf("got %+v", got)
	}
}

func TestWPMBoundsMatchTiming(t *testing.T) {
	if minWPM != timing.MinWPM || maxWPM != timing.MaxWPM {
		t.Fatal("state WPM bounds differ from timing")
	}
}

func TestDirChoice(t *testing.T) {
	env := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}
	home := func() (string, error) { return "/h", nil }
	nohome := func() (string, error) { return "", errors.New("none") }
	if got := stateDir(env(map[string]string{"XDG_STATE_HOME": "/x"}), home); got != filepath.Join("/x", "osmo") {
		t.Errorf("xdg: %q", got)
	}
	if got := stateDir(env(nil), home); got != filepath.Join("/h", ".local", "state", "osmo") {
		t.Errorf("home: %q", got)
	}
	if got := stateDir(env(map[string]string{"XDG_STATE_HOME": "rel"}), home); got != filepath.Join("/h", ".local", "state", "osmo") {
		t.Errorf("relative xdg should be ignored: %q", got)
	}
	if got := stateDir(env(nil), nohome); got != "" {
		t.Errorf("none: %q", got)
	}
}
