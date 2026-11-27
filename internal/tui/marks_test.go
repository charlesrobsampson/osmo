package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// markStore is an in-memory stand-in for what a host wires to Options.SaveMarks,
// Globals, SetGlobal and OpenDoc.
type markStore struct {
	saved   []state.Marks
	globals map[rune]state.Global
	opened  []state.Global
	failing bool
	openErr error
}

func (s *markStore) options(path string) Options {
	if s.globals == nil {
		s.globals = map[rune]state.Global{}
	}
	return Options{
		Path: path,
		SaveMarks: func(m state.Marks) error {
			if s.failing {
				return errors.New("disk full")
			}
			s.saved = append(s.saved, m)
			return nil
		},
		Globals: func() map[rune]state.Global { return s.globals },
		SetGlobal: func(r rune, pos int) error {
			s.globals[r] = state.Global{Path: path, Pos: pos}
			return nil
		},
		OpenDoc: func(p string, pos int) (tea.Cmd, error) {
			if s.openErr != nil {
				return nil, s.openErr
			}
			s.opened = append(s.opened, state.Global{Path: p, Pos: pos})
			return nil, nil
		},
	}
}

// newMarks is a model over the sections document (12 words, headings at 3, 6
// and 9), 40 columns by 9 rows.
func newMarks(t *testing.T, opts Options) (Model, *timing.Engine) {
	t.Helper()
	d := parseMD(t, sections)
	clk := timing.NewFakeClock()
	e := timing.New(d, timing.DefaultConfig(), clk)
	opts.Clock = clk
	next, _ := New(d, e, opts).Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	return next.(Model), e
}

var (
	enter  = tea.KeyPressMsg{Code: tea.KeyEnter}
	tab    = tea.KeyPressMsg{Code: tea.KeyTab}
	escape = tea.KeyPressMsg{Code: tea.KeyEscape}
)

func TestMarkSetAndGo(t *testing.T) {
	// e moves to the next heading (3, 6, 9) and G to the end (11).
	tests := []struct {
		name string
		keys string
		want int
		note string
	}{
		{"letter", "emaG,a", 3, ""},
		{"digit", "em7G,7", 3, ""},
		{"the latest set wins", "emaemaG,a", 6, ""},
		{"unset mark stays and says so", "G,q", 10, "no mark q"},
		{"a key that names no mark cancels the set", "em!G,a", 10, "no mark a"},
		{"a capital without a store says so", "G,B", 10, "no mark B"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e := newMarks(t, (&markStore{}).options("/x.md"))
			m = typed(t, m, tt.keys)
			if e.Pos() != tt.want {
				t.Errorf("at %d, want %d", e.Pos(), tt.want)
			}
			if tt.note != "" && !strings.Contains(m.Render(), tt.note) {
				t.Errorf("no %q in:\n%s", tt.note, m.Render())
			}
		})
	}
}

func TestGoToAKeyThatNamesNoMarkCancelsSilently(t *testing.T) {
	for _, key := range []string{"!", "?", "#", " ", "é"} {
		t.Run(key, func(t *testing.T) {
			m, e := newMarks(t, (&markStore{}).options("/x.md"))
			m = typed(t, m, "G,"+key)
			if out := m.Render(); strings.Contains(out, "no mark") || !strings.Contains(out, "wpm") {
				t.Errorf("not silent:\n%s", out)
			}
			if e.Pos() != 10 {
				t.Errorf("moved to %d", e.Pos())
			}
		})
	}
}

func TestQuitFromTheMarksList(t *testing.T) {
	m, _ := newMarks(t, Options{})
	m = typed(t, m, "M")
	if _, cmd := send(t, m, press('q')); cmd == nil {
		t.Fatal("q did nothing with the list open")
	} else if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Errorf("q gave %T, want a quit", cmd())
	}
}

func TestMarkPromptShowsWhileWaiting(t *testing.T) {
	m, _ := newMarks(t, Options{})
	if out := typed(t, m, "m").Render(); !strings.Contains(out, "m_") {
		t.Errorf("no prompt:\n%s", out)
	}
	if out := typed(t, m, "ma").Render(); !strings.Contains(out, "wpm") {
		t.Errorf("status did not come back:\n%s", out)
	}
}

func TestJumpTrail(t *testing.T) {
	tests := []struct {
		name string
		keys string
		want int
	}{
		{"back walks the large jumps", "eee,,", 6},
		{"back twice", "eee,,,,", 3},
		{"back stops at the oldest", "eee,,,,,,,,", 0},
		{"forward returns", "eee,,,,,.", 6},
		{"forward returns to where back started", "eee,,,,,.,.", 9},
		{"forward at the present stays", "ee,.", 6},
		{"a new jump after back discards the way forward", "eee,,,,G,,,.", 10},
		{"a jump to where you are is no entry", "G,,G,,,,", 0},
		{"a mark jump is on the trail", "emaG,a,,", 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e := newMarks(t, Options{})
			typed(t, m, tt.keys)
			if e.Pos() != tt.want {
				t.Errorf("at %d, want %d", e.Pos(), tt.want)
			}
		})
	}
}

func TestSearchEnterIsOnTheTrail(t *testing.T) {
	m, e := newMarks(t, Options{})
	m, _ = send(t, typed(t, m, "/delta"), enter)
	if e.Pos() != 8 {
		t.Fatalf("search landed on %d", e.Pos())
	}
	typed(t, m, ",,")
	if e.Pos() != 0 {
		t.Errorf("back from a search result went to %d, want 0", e.Pos())
	}
}

func TestSearchStepsAreOnTheTrail(t *testing.T) {
	m, e := newMarks(t, Options{})
	m, _ = send(t, typed(t, m, "/e"), enter)
	first := e.Pos()
	m = typed(t, m, "n")
	if e.Pos() == first {
		t.Fatalf("n stayed on %d", first)
	}
	typed(t, m, ",,")
	if e.Pos() != first {
		t.Errorf("back from n went to %d, want %d", e.Pos(), first)
	}
}

func TestMarksAreSavedOnQuitAndRetried(t *testing.T) {
	s := &markStore{}
	m, _ := newMarks(t, s.options("/x.md"))
	m = typed(t, m, "ema")
	m, _ = send(t, m, saveTickMsg{})
	m, _ = send(t, m, saveTickMsg{})
	if len(s.saved) != 1 {
		t.Fatalf("%d saves, want 1: an unchanged document is not rewritten", len(s.saved))
	}
	if got := s.saved[0]; got.Local['a'] != 3 || len(got.Trail.Entries) != 1 {
		t.Errorf("saved %+v", got)
	}

	s.failing = true
	m = typed(t, m, "emb")
	m, _ = send(t, m, saveTickMsg{})
	s.failing = false
	typed(t, m, "q")
	last := s.saved[len(s.saved)-1]
	if last.Local['b'] != 6 {
		t.Errorf("after a failed save the quit did not retry: %+v", last)
	}
}

func TestSavedMarksComeBack(t *testing.T) {
	var saved state.Marks
	opts := Options{SaveMarks: func(m state.Marks) error { saved = m; return nil }}
	m, _ := newMarks(t, opts)
	typed(t, m, "emaeq")

	opts.Marks = saved
	again, e := newMarks(t, opts)
	again = typed(t, again, ",,")
	if e.Pos() != 3 {
		t.Errorf("trail after a restart: at %d, want 3, the last place left", e.Pos())
	}
	typed(t, again, "G,a")
	if e.Pos() != 3 {
		t.Errorf("mark a at %d after a restart, want 3", e.Pos())
	}
}

func TestCapitalMarkOpensAnotherDocument(t *testing.T) {
	s := &markStore{}
	a, _ := newMarks(t, s.options("/docs/a.md"))
	typed(t, a, "emA")
	if got := s.globals['A']; got != (state.Global{Path: "/docs/a.md", Pos: 3}) {
		t.Fatalf("global mark %+v", got)
	}

	b, e := newMarks(t, s.options("/docs/b.md"))
	typed(t, b, ",A")
	if len(s.opened) != 1 || s.opened[0] != (state.Global{Path: "/docs/a.md", Pos: 3}) {
		t.Errorf("opened %+v", s.opened)
	}
	if e.Pos() != 0 {
		t.Errorf("the reader moved to %d before the host switched", e.Pos())
	}

	s.opened = nil
	a2, e2 := newMarks(t, s.options("/docs/a.md"))
	typed(t, a2, "G,A")
	if len(s.opened) != 0 || e2.Pos() != 3 {
		t.Errorf("same document: opened %+v, at %d", s.opened, e2.Pos())
	}
}

func TestCapitalMarkWithoutHostSaysSo(t *testing.T) {
	s := &markStore{globals: map[rune]state.Global{'A': {Path: "/docs/a.md", Pos: 3}}}
	opts := s.options("/docs/b.md")
	opts.OpenDoc = nil
	m, _ := newMarks(t, opts)
	if out := typed(t, m, ",A").Render(); !strings.Contains(out, "cannot open a.md") {
		t.Errorf("no message:\n%s", out)
	}
}

func TestCapitalMarkToAMissingDocumentStays(t *testing.T) {
	s := &markStore{globals: map[rune]state.Global{'A': {Path: "/docs/a.md", Pos: 3}}, openErr: errors.New("gone")}
	m, e := newMarks(t, s.options("/docs/b.md"))
	m = typed(t, m, "G,A")
	if e.Pos() != 10 || !strings.Contains(m.Render(), "cannot open a.md") {
		t.Errorf("at %d:\n%s", e.Pos(), m.Render())
	}
}

func TestMarksList(t *testing.T) {
	s := &markStore{globals: map[rune]state.Global{'B': {Path: "/docs/other.md", Pos: 5}}}
	m, e := newMarks(t, s.options("/x.md"))
	m = typed(t, m, "emaeemb")
	m = typed(t, m, "M")
	out := m.Render()
	for _, want := range []string{"[Marks]", "Trail", "> B  other.md", "a  One alpha beta", "b  Three epsilon"} {
		if !strings.Contains(out, want) {
			t.Errorf("marks tab lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Errorf("colorless render has escapes:\n%q", out)
	}
	if n := len(lines(m)); n != 10 {
		t.Errorf("%d lines, want 10", n)
	}
	if typed(t, m, "G"); e.Pos() != 9 {
		t.Errorf("a key moved the reader behind the list: %d", e.Pos())
	}

	m, _ = send(t, m, tab)
	out = m.Render()
	for _, want := range []string{"Marks", "[Trail]", "54%  Two", "27%  One", "0%  Intro"} {
		if !strings.Contains(out, want) {
			t.Errorf("trail tab lacks %q:\n%s", want, out)
		}
	}

	m, _ = send(t, m, tab)
	m = typed(t, m, "j")
	m, _ = send(t, m, enter)
	if e.Pos() != 3 {
		t.Errorf("enter on mark a went to %d, want 3", e.Pos())
	}
	if !strings.Contains(m.Render(), "wpm") {
		t.Errorf("list still open after enter:\n%s", m.Render())
	}
}

func TestMarksListEnterOnOtherDocumentOpensIt(t *testing.T) {
	s := &markStore{globals: map[rune]state.Global{'B': {Path: "/docs/other.md", Pos: 5}}}
	m, _ := newMarks(t, s.options("/x.md"))
	m = typed(t, m, "M")
	send(t, m, enter)
	if len(s.opened) != 1 || s.opened[0].Pos != 5 {
		t.Errorf("opened %+v", s.opened)
	}
}

func TestMarksListTrailEnterGoesThereWithoutGrowingTrail(t *testing.T) {
	m, e := newMarks(t, Options{})
	m = typed(t, m, "eeM")
	m, _ = send(t, m, tab)
	m, _ = send(t, m, enter) // newest first: the entry for 3
	if e.Pos() != 3 {
		t.Fatalf("at %d, want 3", e.Pos())
	}
	typed(t, m, ",,")
	if e.Pos() != 0 {
		t.Errorf("back from the chosen entry went to %d, want 0", e.Pos())
	}
}

func TestMarksListEscCloses(t *testing.T) {
	m, e := newMarks(t, Options{})
	m = typed(t, m, "M")
	m, _ = send(t, m, escape)
	typed(t, m, "G")
	if e.Pos() != 10 {
		t.Errorf("reader still behind the list: %d", e.Pos())
	}
}

func TestMarksListWideScreenKeepsReader(t *testing.T) {
	m, _ := newMarks(t, Options{})
	m = typed(t, resize(t, m, 80, 10), "M")
	if !strings.Contains(m.Render(), "[Marks]") || !strings.Contains(m.Render(), "Intro") {
		t.Errorf("list does not sit beside the reader:\n%s", m.Render())
	}
}
