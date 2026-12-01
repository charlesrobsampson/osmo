package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSweepTempsRemovesOnlyStaleOwnTemps(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s := newStore(t)
	cases := []struct {
		rel     string
		age     time.Duration
		removed bool
	}{
		{".osmo-save-a.tmp", 25 * time.Hour, true},
		{"resume/.osmo-save-b.tmp", 48 * time.Hour, true},
		{"cache/epub/abc/.osmo-save-c.tmp", 30 * time.Hour, true},
		{"resume/.osmo-save-young.tmp", time.Hour, false},
		{"resume/notes.tmp", 48 * time.Hour, false},
		{"resume/.tmp-old", 48 * time.Hour, false},
		{"resume/osmo-save-d", 48 * time.Hour, false},
		{"resume/abc.json", 48 * time.Hour, false},
	}
	for _, c := range cases {
		p := filepath.Join(s.Dir, c.rel)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte("x"), 0o600)
		mod := now.Add(-c.age)
		os.Chtimes(p, mod, mod)
	}

	n, err := s.SweepTemps(now)
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, c := range cases {
		_, statErr := os.Stat(filepath.Join(s.Dir, c.rel))
		if gone := os.IsNotExist(statErr); gone != c.removed {
			t.Errorf("%s: removed = %v, want %v", c.rel, gone, c.removed)
		}
		if c.removed {
			want++
		}
	}
	if n != want {
		t.Errorf("count = %d, want %d", n, want)
	}
}

func TestSweepTempsWithoutStoreDoesNothing(t *testing.T) {
	var s *Store
	if n, err := s.SweepTemps(time.Now()); n != 0 || err != nil {
		t.Fatalf("%d %v", n, err)
	}
	if n, err := (&Store{}).SweepTemps(time.Now()); n != 0 || err != nil {
		t.Fatalf("%d %v", n, err)
	}
}
