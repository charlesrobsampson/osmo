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
)

func resumeEnv(t *testing.T) (*fakeEnv, *state.Store) {
	t.Helper()
	f := newFakeEnv(nil, true)
	s := &state.Store{Dir: filepath.Join(t.TempDir(), "osmo")}
	f.env.store = s
	return f, s
}

func TestResumesSavedPositionAndSpeed(t *testing.T) {
	f, s := resumeEnv(t)
	p := write(t, "a.txt", "alpha beta gamma delta epsilon\n")
	if err := s.Save(p, state.Resume{Pos: 3, WPM: 400}); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{p}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if v := viewOf(t, f.started); !strings.Contains(v, "delta") || !strings.Contains(v, "400") {
		t.Errorf("not resumed at word 4 and 400 wpm:\n%s", v)
	}
}

func TestResumeClampsWhenDocumentShrank(t *testing.T) {
	f, s := resumeEnv(t)
	p := write(t, "a.txt", "alpha beta\n")
	s.Save(p, state.Resume{Pos: 500})
	var out, errb bytes.Buffer
	if code := runWith([]string{p}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	viewOf(t, f.started) // must not panic
}

func TestQuitSavesForNextOpen(t *testing.T) {
	f, s := resumeEnv(t)
	p := write(t, "a.txt", "alpha beta gamma delta\n")
	var out, errb bytes.Buffer
	runWith([]string{p}, &out, &errb, f.env)
	m := f.started
	m, _ = m.Update(tea.KeyPressMsg{Code: 'l', Text: "l"}) // next sentence: the end
	m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if got := s.Load(p, 4); got.Pos == 0 {
		t.Fatalf("nothing saved: %+v", got)
	}
}

func TestNoStoreOrNoDirKeepsNothing(t *testing.T) {
	f := newFakeEnv(nil, true)
	f.env.store = &state.Store{}
	var out, errb bytes.Buffer
	p := write(t, "a.txt", "alpha beta\n")
	if code := runWith([]string{p}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if f.started.Init() != nil {
		t.Error("save timer started with no state directory")
	}
}

func TestCapitalMarkOpensTheOtherDocumentAtItsPlace(t *testing.T) {
	f, s := resumeEnv(t)
	a := write(t, "a.txt", "alpha beta gamma delta epsilon\n")
	b := write(t, "b.txt", "one two three\n")
	keys := func(m tea.Model, text string) tea.Model {
		for _, r := range text {
			m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		return m
	}
	var shown []string
	script := []string{"GmAq", ",A"}
	f.env.start = func(m tea.Model, _ io.Reader) error {
		f.runs++
		if f.runs > len(script) {
			shown = append(shown, viewOf(t, m))
			return nil
		}
		keys(m, script[f.runs-1])
		return nil
	}
	var out, errb bytes.Buffer
	if code := runWith([]string{a}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if code := runWith([]string{b}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if f.runs != 3 || len(shown) != 1 || !strings.Contains(shown[0], "epsilon") {
		t.Fatalf("runs %d, shown %q: want the third run on a.txt at its last word", f.runs, shown)
	}
	if g := s.Globals()['A']; g.Pos != 4 {
		t.Errorf("global mark %+v", g)
	}
}

func TestCapitalMarkToADeletedDocumentStaysPut(t *testing.T) {
	f, _ := resumeEnv(t)
	a := write(t, "a.txt", "alpha beta gamma\n")
	b := write(t, "b.txt", "one two three\n")
	var shown string
	f.env.start = func(m tea.Model, _ io.Reader) error {
		f.runs++
		if f.runs == 1 {
			for _, r := range "GmAq" {
				m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
			}
			return nil
		}
		if err := os.Remove(a); err != nil {
			return err
		}
		for _, r := range ",A" {
			m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		shown = viewOf(t, m)
		return nil
	}
	var out, errb bytes.Buffer
	runWith([]string{a}, &out, &errb, f.env)
	if code := runWith([]string{b}, &out, &errb, f.env); code != 0 {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if f.runs != 2 || !strings.Contains(shown, "cannot open a.txt") {
		t.Errorf("runs %d; want the reader kept on b.txt with a message:\n%s", f.runs, shown)
	}
}
