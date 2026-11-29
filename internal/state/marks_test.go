package state

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

func TestTrailRules(t *testing.T) {
	push := func(ps ...int) func(*Trail) {
		return func(tr *Trail) {
			for _, p := range ps {
				tr.Push(p)
			}
		}
	}
	tests := []struct {
		name string
		do   func(*Trail)
		want []int
		cur  int
	}{
		{"consecutive duplicates collapse", push(5, 5, 5), []int{5}, 1},
		{"non-consecutive repeats stay", push(5, 7, 5), []int{5, 7, 5}, 3},
		{"back then new jump discards the forward trail", func(tr *Trail) {
			push(1, 2, 3)(tr)
			tr.Back(9) // now on 3, with 9 recorded after it
			tr.Back(0)
			tr.Push(4)
		}, []int{1, 2, 4}, 3},
		{"forward after back returns to where the reader was", func(tr *Trail) {
			push(1, 2)(tr)
			tr.Back(9)
			tr.Forward()
		}, []int{1, 2, 9}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tr Trail
			tt.do(&tr)
			if !slices.Equal(tr.Entries, tt.want) || tr.Cur != tt.cur {
				t.Fatalf("got %v cur %d; want %v cur %d", tr.Entries, tr.Cur, tt.want, tt.cur)
			}
		})
	}
}

func TestTrail101stDropsOldest(t *testing.T) {
	var tr Trail
	for i := 0; i <= MaxTrail; i++ {
		tr.Push(i)
	}
	if len(tr.Entries) != MaxTrail || tr.Entries[0] != 1 || tr.Entries[MaxTrail-1] != MaxTrail {
		t.Fatalf("got %d entries from %d to %d", len(tr.Entries), tr.Entries[0], tr.Entries[len(tr.Entries)-1])
	}
}

func TestTrailEnds(t *testing.T) {
	var tr Trail
	if _, ok := tr.Back(3); ok {
		t.Error("back on an empty trail moved")
	}
	if _, ok := tr.Forward(); ok {
		t.Error("forward at the present moved")
	}
	tr.Push(1)
	if p, ok := tr.Back(8); !ok || p != 1 {
		t.Errorf("back got %d, %v", p, ok)
	}
	if _, ok := tr.Back(8); ok {
		t.Error("back past the oldest moved")
	}
	if p, ok := tr.Forward(); !ok || p != 8 {
		t.Errorf("forward got %d, %v", p, ok)
	}
}

func TestMarksRoundTripKeepsResume(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	var m Marks
	m.Set('a', 4)
	m.Set('7', 9)
	m.Trail.Push(2)
	m.Trail.Push(6)
	if err := s.Save(p, Resume{Pos: 3, WPM: 300}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveMarks(p, m); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(p, 100); got != (Resume{Pos: 3, WPM: 300}) {
		t.Fatalf("resume lost: %+v", got)
	}
	if err := s.Save(p, Resume{Pos: 5, WPM: 320}); err != nil {
		t.Fatal(err)
	}
	got := s.LoadMarks(p, 100)
	if got.Local['a'] != 4 || got.Local['7'] != 9 || !slices.Equal(got.Trail.Entries, []int{2, 6}) || got.Trail.Cur != 2 {
		t.Fatalf("marks lost by a resume save: %+v", got)
	}
}

func TestOldResumeFileLoadsWithoutMarks(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if err := os.MkdirAll(filepath.Dir(s.file(p)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.file(p), []byte(`{"v":1,"pos":4,"wpm":250}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(p, 10); got != (Resume{Pos: 4, WPM: 250}) {
		t.Fatalf("got %+v", got)
	}
	if m := s.LoadMarks(p, 10); len(m.Local) != 0 || len(m.Trail.Entries) != 0 {
		t.Fatalf("got %+v", m)
	}
}

func TestDamagedMarksKeepResume(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if err := os.MkdirAll(filepath.Dir(s.file(p)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.file(p), []byte(`{"v":1,"pos":4,"wpm":250,"marks":"x","trail":{"a":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.Load(p, 10); got.Pos != 4 {
		t.Fatalf("got %+v", got)
	}
	if m := s.LoadMarks(p, 10); len(m.Local) != 0 || len(m.Trail.Entries) != 0 {
		t.Fatalf("got %+v", m)
	}
}

func TestLoadMarksDropsOutOfRange(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	var m Marks
	m.Set('a', 2)
	m.Set('b', 50)
	m.Trail.Push(1)
	m.Trail.Push(60)
	m.Trail.Push(3)
	m.Trail.Push(10) // the end of a ten-word document
	if err := s.SaveMarks(p, m); err != nil {
		t.Fatal(err)
	}
	got := s.LoadMarks(p, 10)
	if _, ok := got.Local['b']; ok || got.Local['a'] != 2 {
		t.Errorf("marks %v", got.Local)
	}
	if !slices.Equal(got.Trail.Entries, []int{1, 3, 10}) || got.Trail.Cur != 3 {
		t.Errorf("trail %+v", got.Trail)
	}
}

func TestMarksFailedRenameKeepsOld(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	var m Marks
	m.Set('a', 1)
	if err := s.SaveMarks(p, m); err != nil {
		t.Fatal(err)
	}
	m.Set('a', 2)
	s.rename = func(string, string) error { return errors.New("boom") }
	if s.SaveMarks(p, m) == nil {
		t.Fatal("want error")
	}
	if got := s.LoadMarks(p, 10); got.Local['a'] != 1 {
		t.Fatalf("got %v", got.Local)
	}
}

func TestGlobals(t *testing.T) {
	s := newStore(t)
	a, b := docFile(t, "a.md"), docFile(t, "b.md")
	if err := s.SetGlobal('A', a, 3); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGlobal('B', b, 8); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGlobal('A', b, 1); err != nil {
		t.Fatal(err)
	}
	got := s.Globals()
	if got['A'] != (Global{Path: b, Pos: 1}) || got['B'] != (Global{Path: b, Pos: 8}) || len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if s.SetGlobal('a', a, 1) == nil {
		t.Error("lowercase accepted as global")
	}
	if g := (&Store{}).Globals(); len(g) != 0 {
		t.Error("zero store has globals")
	}
}

func TestPropTrailClampAfterShrink(t *testing.T) {
	rapid.Check(t, func(rt *rapid.T) {
		var tr Trail
		for range rapid.IntRange(0, 300).Draw(rt, "ops") {
			switch rapid.IntRange(0, 2).Draw(rt, "op") {
			case 0:
				tr.Push(rapid.IntRange(0, 500).Draw(rt, "from"))
			case 1:
				tr.Back(rapid.IntRange(0, 500).Draw(rt, "at"))
			default:
				tr.Forward()
			}
			if len(tr.Entries) > MaxTrail || tr.Cur < 0 || tr.Cur > len(tr.Entries) {
				rt.Fatalf("invalid trail %+v", tr)
			}
		}
		words := rapid.IntRange(0, 500).Draw(rt, "words")
		tr.clamp(words)
		if tr.Cur < 0 || tr.Cur > len(tr.Entries) {
			rt.Fatalf("cur %d of %d", tr.Cur, len(tr.Entries))
		}
		for _, p := range tr.Entries {
			if p < 0 || p > words {
				rt.Fatalf("entry %d outside %d words", p, words)
			}
		}
	})
}

func TestPropMarksRoundTrip(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	rapid.Check(t, func(rt *rapid.T) {
		var m Marks
		for range rapid.IntRange(0, 20).Draw(rt, "n") {
			m.Set(rapid.RuneFrom([]rune("abcxyz0159")).Draw(rt, "r"), rapid.IntRange(0, 99).Draw(rt, "pos"))
		}
		for range rapid.IntRange(0, 150).Draw(rt, "jumps") {
			m.Trail.Push(rapid.IntRange(0, 99).Draw(rt, "from"))
		}
		if err := s.SaveMarks(p, m); err != nil {
			rt.Fatal(err)
		}
		got := s.LoadMarks(p, 100)
		if len(got.Local) != len(m.Local) || !slices.Equal(got.Trail.Entries, m.Trail.Entries) || got.Trail.Cur != m.Trail.Cur {
			rt.Fatalf("got %+v, want %+v", got, m)
		}
		for r, pos := range m.Local {
			if got.Local[r] != pos {
				rt.Fatalf("mark %c: %d vs %d", r, got.Local[r], pos)
			}
		}
	})
}

func TestFoldsSurviveResumeSavesAndOldFilesHaveNone(t *testing.T) {
	s := newStore(t)
	p := docFile(t, "a.md")
	if got := s.LoadMarks(p, 100).Folds; got != nil {
		t.Fatalf("no file: folds %v", got)
	}
	if err := s.SaveMarks(p, Marks{Folds: []int{30, 10, 10}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(p, Resume{Pos: 5, WPM: 300}); err != nil {
		t.Fatal(err)
	}
	if got := s.LoadMarks(p, 100).Folds; len(got) != 2 || got[0] != 10 || got[1] != 30 {
		t.Fatalf("folds after a resume save: %v", got)
	}
	if got := s.LoadMarks(p, 20).Folds; len(got) != 1 || got[0] != 10 {
		t.Fatalf("folds past the end kept: %v", got)
	}
}
