package state

import (
	"os"
	"path/filepath"
	"testing"

	"pgregory.net/rapid"
)

func TestPropPositionNeverExceedsWords(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	rapid.Check(t, func(rt *rapid.T) {
		pos := rapid.Int().Draw(rt, "pos")
		wpm := rapid.Int().Draw(rt, "wpm")
		words := rapid.IntRange(0, 1<<20).Draw(rt, "words")
		if err := s.Save(p, Resume{Pos: pos, WPM: wpm}); err != nil {
			rt.Fatal(err)
		}
		got := s.Load(p, words)
		if got.Pos < 0 || got.Pos > words {
			rt.Fatalf("pos %d outside 0..%d", got.Pos, words)
		}
		if pos >= 0 && pos <= words && got.Pos != pos {
			rt.Fatalf("pos %d changed to %d", pos, got.Pos)
		}
		if got.WPM != 0 && (got.WPM < minWPM || got.WPM > maxWPM) {
			rt.Fatalf("wpm %d out of range", got.WPM)
		}
	})
}

func TestPropArbitraryBytesLoadSafely(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	path := s.file(p)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	rapid.Check(t, func(rt *rapid.T) {
		b := rapid.SliceOf(rapid.Byte()).Draw(rt, "bytes")
		words := rapid.IntRange(0, 1000).Draw(rt, "words")
		if err := os.WriteFile(path, b, 0o600); err != nil {
			rt.Fatal(err)
		}
		if got := s.Load(p, words); got.Pos < 0 || got.Pos > words {
			rt.Fatalf("pos %d outside 0..%d", got.Pos, words)
		}
	})
}

func TestPropFoldsRoundTrip(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	rapid.Check(t, func(rt *rapid.T) {
		words := rapid.IntRange(1, 5000).Draw(rt, "words")
		folds := rapid.SliceOf(rapid.IntRange(-10, words+10)).Draw(rt, "folds")
		if err := s.SaveMarks(p, Marks{Folds: folds}); err != nil {
			rt.Fatal(err)
		}
		got := s.LoadMarks(p, words).Folds
		want := map[int]bool{}
		for _, f := range folds {
			if f >= 0 && f < words {
				want[f] = true
			}
		}
		if len(got) != len(want) {
			rt.Fatalf("saved %v for %d words, loaded %v", folds, words, got)
		}
		for i, f := range got {
			if !want[f] || i > 0 && got[i-1] >= f {
				rt.Fatalf("saved %v for %d words, loaded %v", folds, words, got)
			}
		}
	})
}
