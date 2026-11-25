package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

func TestLastRoundTrip(t *testing.T) {
	s := newStore(t)
	if _, ok := s.Last(); ok {
		t.Fatal("fresh store has a last document")
	}
	p := docFile(t, "a.md")
	if err := s.SaveLast(p); err != nil {
		t.Fatal(err)
	}
	got, ok := s.Last()
	if !ok || got != p {
		t.Fatalf("got %q, %v; want %q", got, ok, p)
	}
}

func TestLastStoresAbsolutePath(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	dir, name := filepath.Split(p)
	t.Chdir(dir)
	if err := s.SaveLast(name); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Last(); !filepath.IsAbs(got) {
		t.Fatalf("stored %q, want absolute", got)
	}
}

func TestLastBadFilesMeanNone(t *testing.T) {
	for name, content := range map[string]string{
		"corrupt":       "{nope",
		"wrong version": `{"v":9,"path":"/x"}`,
		"empty path":    `{"v":1,"path":""}`,
		"relative path": `{"v":1,"path":"x/y"}`,
		"empty file":    "",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			if err := os.MkdirAll(s.Dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.lastFile(), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if p, ok := s.Last(); ok {
				t.Fatalf("got %q, want none", p)
			}
		})
	}
}

func TestLastFailedRenameKeepsOld(t *testing.T) {
	s := newStore(t)
	a, b := docFile(t, "a.md"), docFile(t, "b.md")
	if err := s.SaveLast(a); err != nil {
		t.Fatal(err)
	}
	s.rename = func(string, string) error { return errors.New("boom") }
	if err := s.SaveLast(b); err == nil {
		t.Fatal("want error")
	}
	if got, _ := s.Last(); got != a {
		t.Fatalf("got %q, want old %q", got, a)
	}
	entries, _ := os.ReadDir(s.Dir)
	for _, e := range entries {
		if e.Name() != "last.json" {
			t.Errorf("leftover %s", e.Name())
		}
	}
}

func TestLastNoDir(t *testing.T) {
	var s *Store
	if err := s.SaveLast("/x"); err == nil {
		t.Error("nil store saved")
	}
	if _, ok := (&Store{}).Last(); ok {
		t.Error("zero store has last")
	}
}

func TestPropLast(t *testing.T) {
	s := newStore(t)
	rapid.Check(t, func(rt *rapid.T) {
		name := rapid.StringMatching(`[a-z0-9 ._-]{1,20}`).Draw(rt, "name")
		p := filepath.Join(string(filepath.Separator), "docs", name)
		if err := s.SaveLast(p); err != nil {
			rt.Fatal(err)
		}
		if got, ok := s.Last(); !ok || got != filepath.Clean(p) {
			rt.Fatalf("got %q %v want %q", got, ok, p)
		}
	})
	rapid.Check(t, func(rt *rapid.T) {
		b := rapid.SliceOf(rapid.Byte()).Draw(rt, "bytes")
		os.MkdirAll(s.Dir, 0o700)
		if err := os.WriteFile(s.lastFile(), b, 0o600); err != nil {
			rt.Fatal(err)
		}
		if p, ok := s.Last(); ok && !filepath.IsAbs(p) {
			rt.Fatalf("relative %q accepted", p)
		}
	})
}
