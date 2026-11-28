package state

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

func names(paths []string) []string {
	var out []string
	for _, p := range paths {
		out = append(out, filepath.Base(p))
	}
	return out
}

func TestRecentsNewestFirst(t *testing.T) {
	s := newStore(t)
	a, b, c := docFile(t, "a.md"), docFile(t, "b.md"), docFile(t, "c.md")
	steps := []struct {
		open string
		want []string
	}{
		{a, []string{"a.md"}},
		{b, []string{"b.md", "a.md"}},
		{c, []string{"c.md", "b.md", "a.md"}},
		{a, []string{"a.md", "c.md", "b.md"}}, // opened again: moves to the front, once
		{a, []string{"a.md", "c.md", "b.md"}},
	}
	for _, st := range steps {
		if err := s.AddRecent(st.open); err != nil {
			t.Fatal(err)
		}
		if got := names(s.Recents()); !slices.Equal(got, st.want) {
			t.Fatalf("after %s: got %v, want %v", filepath.Base(st.open), got, st.want)
		}
	}
}

func TestRecentsKeepTheLastMax(t *testing.T) {
	s := newStore(t)
	for i := range MaxRecents + 5 {
		if err := s.AddRecent(docFile(t, fmt.Sprintf("f%02d.md", i))); err != nil {
			t.Fatal(err)
		}
	}
	got := names(s.Recents())
	if len(got) != MaxRecents || got[0] != fmt.Sprintf("f%02d.md", MaxRecents+4) || got[MaxRecents-1] != "f05.md" {
		t.Errorf("got %v", got)
	}
}

func TestRecentsDropFilesThatAreGone(t *testing.T) {
	s := newStore(t)
	a, b := docFile(t, "a.md"), docFile(t, "b.md")
	for _, p := range []string{a, b} {
		if err := s.AddRecent(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	if got := names(s.Recents()); !slices.Equal(got, []string{"a.md"}) {
		t.Errorf("got %v, want only a.md", got)
	}
}

func TestRecentsStoreAbsolutePaths(t *testing.T) {
	s := newStore(t)
	dir, name := filepath.Split(docFile(t, "a.md"))
	t.Chdir(dir)
	if err := s.AddRecent(name); err != nil {
		t.Fatal(err)
	}
	if got := s.Recents(); len(got) != 1 || !filepath.IsAbs(got[0]) {
		t.Errorf("got %v, want one absolute path", got)
	}
}

func TestRecentsBadFilesMeanNone(t *testing.T) {
	for name, content := range map[string]string{
		"corrupt":       "{nope",
		"wrong version": `{"v":9,"paths":["/x"]}`,
		"empty file":    "",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore(t)
			if err := os.MkdirAll(s.Dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.recentsFile(), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := s.Recents(); len(got) != 0 {
				t.Errorf("got %v, want none", got)
			}
			p := docFile(t, "a.md")
			if err := s.AddRecent(p); err != nil {
				t.Fatalf("a bad file must be replaced: %v", err)
			}
			if got := s.Recents(); len(got) != 1 {
				t.Errorf("got %v after adding", got)
			}
		})
	}
}

func TestNoStoreKeepsNoRecents(t *testing.T) {
	for _, s := range []*Store{nil, {}} {
		if err := s.AddRecent(docFile(t, "a.md")); err == nil {
			t.Error("want an error when there is nowhere to save")
		}
		if got := s.Recents(); got != nil {
			t.Errorf("got %v", got)
		}
	}
}

func TestPropRecentsHaveNoRepeatsAndNeverPassTheCap(t *testing.T) {
	s := newStore(t)
	files := make([]string, 30)
	for i := range files {
		files[i] = docFile(t, fmt.Sprintf("p%02d.md", i))
	}
	rapid.Check(t, func(rt *rapid.T) {
		if err := os.RemoveAll(s.Dir); err != nil {
			rt.Fatal(err)
		}
		opens := rapid.SliceOfN(rapid.IntRange(0, len(files)-1), 1, 60).Draw(rt, "opens")
		for _, i := range opens {
			if err := s.AddRecent(files[i]); err != nil {
				rt.Fatal(err)
			}
		}
		got := s.Recents()
		if len(got) > MaxRecents || len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(got) {
			rt.Fatalf("got %v", names(got))
		}
		if got[0] != files[opens[len(opens)-1]] {
			rt.Fatalf("newest is %s, last opened %s", filepath.Base(got[0]), filepath.Base(files[opens[len(opens)-1]]))
		}
	})
}
