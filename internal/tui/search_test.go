package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// Words: the0 cat1 sat.2 | The3 Cat4 ran.5 | A6 dog7 barked8 at9 the10 CAT11
const searchText = "the cat sat. The Cat ran.\n\nA dog barked at the CAT"

func newSearch(t *testing.T, width int) (Model, *timing.Engine, *[]jump) {
	t.Helper()
	d, err := doc.ParseText(strings.NewReader(searchText))
	if err != nil {
		t.Fatal(err)
	}
	m, e, jumps := newJumpTest(t, d)
	return resize(t, m, width, 10), e, jumps
}

func typed(t *testing.T, m Model, s string) Model {
	t.Helper()
	m, _ = typeKeys(t, m, s)
	return m
}

func lines(m Model) []string { return strings.Split(m.Render(), "\n") }

func TestSearchPromptAndResults(t *testing.T) {
	m, e, _ := newSearch(t, 80)
	m = typed(t, m, "/cat")
	out := m.Render()
	if got := lines(m); len(got) != 10 {
		t.Fatalf("%d lines, want 10", len(got))
	}
	for _, want := range []string{"/cat", "1/3", "> the cat sat."} {
		if !strings.Contains(out, want) {
			t.Errorf("render lacks %q:\n%s", want, out)
		}
	}
	if e.Pos() != 0 {
		t.Errorf("typing moved the reader to %d", e.Pos())
	}
	if _, progress, prompt := statusLines(m); !strings.Contains(progress, "wpm") || !strings.HasPrefix(prompt, "/cat") {
		t.Errorf("prompting should leave the progress row and fill the message row: %q / %q", progress, prompt)
	}
}

func TestSearchKeysTypeIntoPrompt(t *testing.T) {
	m, _, _ := newSearch(t, 80)
	m = typed(t, m, "/q j t 5")
	if !strings.Contains(m.Render(), "/q j t 5") {
		t.Errorf("keys did not type:\n%s", m.Render())
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if !strings.Contains(m.Render(), "/q j t ") || strings.Contains(m.Render(), "/q j t 5") {
		t.Errorf("backspace did not delete:\n%s", m.Render())
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if strings.Contains(m.Render(), "/q") {
		t.Errorf("ctrl+u did not clear:\n%s", m.Render())
	}
	_, cmd := send(t, m, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c did not quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("ctrl+c did not quit")
	}
}

func TestSearchPaste(t *testing.T) {
	m, _, _ := newSearch(t, 80)
	m = typed(t, m, "/")
	m, _ = send(t, m, tea.PasteMsg{Content: "sat.\nThe"})
	if !strings.Contains(m.Render(), "/sat. The") || !strings.Contains(m.Render(), "1/1") {
		t.Errorf("paste:\n%s", m.Render())
	}
}

func TestSearchEnterJumpsAndStaysPaused(t *testing.T) {
	tests := []struct {
		name  string
		start int
		keys  string
		want  int
	}{
		{"first match at or after the reader", 0, "/cat\n", 1},
		{"later start", 2, "/cat\n", 4},
		{"wraps to the first", 8, "/dog\n", 7},
		{"smart case exact", 0, "/Cat\n", 4},
		{"across a sentence", 0, "/sat. the\n", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e, jumps := newSearch(t, 80)
			e.Seek(tt.start)
			m, _ = send(t, m, press(' '))
			if !m.Playing() {
				t.Fatal("not playing before /")
			}
			for _, r := range tt.keys {
				if r == '\n' {
					m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
				} else {
					m, _ = send(t, m, press(r))
				}
			}
			if e.Pos() != tt.want || m.Playing() {
				t.Errorf("pos %d playing %v, want %d paused", e.Pos(), m.Playing(), tt.want)
			}
			if len(*jumps) != 1 || (*jumps)[0] != (jump{tt.start, tt.want}) {
				t.Errorf("jumps %v", *jumps)
			}
		})
	}
}

func TestSearchSlashPauses(t *testing.T) {
	m, _, _ := newSearch(t, 80)
	m, _ = send(t, m, press(' '))
	m = typed(t, m, "/")
	if m.Playing() {
		t.Error("still playing under the prompt")
	}
}

func TestSearchSelectionAndEnter(t *testing.T) {
	m, e, _ := newSearch(t, 80)
	m = typed(t, m, "/cat")
	m = tkey(t, m, "down")
	m = tkey(t, m, "down")
	m = tkey(t, m, "enter")
	if e.Pos() != 11 {
		t.Errorf("pos %d, want 11", e.Pos())
	}
	if !strings.Contains(m.Render(), "*") {
		t.Errorf("no * on the current result:\n%s", m.Render())
	}
}

func TestSearchNoMatch(t *testing.T) {
	m, e, jumps := newSearch(t, 80)
	e.Seek(3)
	m = typed(t, m, "/zebra")
	if !strings.Contains(m.Render(), "no matches") {
		t.Errorf("render:\n%s", m.Render())
	}
	m = tkey(t, m, "enter")
	m = typed(t, m, "nn")
	if e.Pos() != 3 || len(*jumps) != 0 {
		t.Errorf("pos %d jumps %v, want to stay", e.Pos(), *jumps)
	}
	if strings.Contains(m.Render(), "/zebra") {
		t.Errorf("prompt still open:\n%s", m.Render())
	}
}

func TestSearchEsc(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enter   bool
		wantPos int
		message string
	}{
		{"in the prompt returns", false, 2, "back at the start of the search"},
		{"after enter stays", true, 4, "search closed, staying here (,, goes back)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, e, jumps := newSearch(t, 80)
			e.Seek(2)
			m = typed(t, m, "/cat")
			if tc.enter {
				m = tkey(t, m, "enter")
			}
			*jumps = nil
			m = tkey(t, m, "esc")
			if e.Pos() != tc.wantPos || len(*jumps) != 0 {
				t.Errorf("pos %d jumps %v, want %d and none", e.Pos(), *jumps, tc.wantPos)
			}
			out := m.Render()
			if strings.Contains(out, "/cat") || strings.Contains(out, "the cat") || !strings.Contains(out, tc.message) {
				t.Errorf("want search closed and %q:\n%s", tc.message, out)
			}
			m = typed(t, m, "n")
			if e.Pos() != tc.wantPos {
				t.Errorf("n moved after Esc to %d", e.Pos())
			}
		})
	}
}

func TestSearchEscWhereEnterDidNotMove(t *testing.T) {
	m, e, _ := newSearch(t, 80)
	e.Seek(1)
	m = typed(t, m, "/cat")
	m = tkey(t, m, "enter")
	m = tkey(t, m, "esc")
	out := m.Render()
	if e.Pos() != 1 || !strings.Contains(out, "search closed, staying here") || strings.Contains(out, ",,") {
		t.Errorf("pos %d, want 1 and no ,, hint:\n%s", e.Pos(), out)
	}
}

func TestSearchReturnKeyAfterEsc(t *testing.T) {
	m, e, _ := newSearch(t, 80)
	e.Seek(2)
	m = typed(t, m, "/cat")
	m = tkey(t, m, "enter")
	m = tkey(t, m, "esc")
	m = typed(t, m, ",,")
	if e.Pos() != 2 {
		t.Errorf(",, went to %d, want the start of the search at 2", e.Pos())
	}
}

func TestSearchTCloseKeepsPlace(t *testing.T) {
	m, e, _ := newSearch(t, 80)
	m = typed(t, m, "/cat")
	m = tkey(t, m, "enter")
	m = tkey(t, m, "t")
	if e.Pos() != 1 || strings.Contains(m.Render(), "the cat") {
		t.Errorf("pos %d:\n%s", e.Pos(), m.Render())
	}
}

func TestSearchNextPrev(t *testing.T) {
	tests := []struct {
		keys string
		want int
	}{
		{"n", 4},
		{"nn", 11},
		{"nnn", 1}, // wraps
		{"N", 11},  // wraps back
		{"NN", 4},
	}
	for _, tt := range tests {
		t.Run(tt.keys, func(t *testing.T) {
			m, e, jumps := newSearch(t, 80)
			m = typed(t, m, "/cat")
			m = tkey(t, m, "enter") // at 1
			*jumps = nil
			m = typed(t, m, tt.keys)
			if e.Pos() != tt.want || m.Playing() {
				t.Errorf("pos %d, want %d", e.Pos(), tt.want)
			}
			if len(*jumps) != len(tt.keys) {
				t.Errorf("jumps %v", *jumps)
			}
		})
	}
}

func TestSearchNextWithoutQuery(t *testing.T) {
	m, e, _ := newSearch(t, 80)
	typed(t, m, "nN")
	if e.Pos() != 0 {
		t.Errorf("pos %d", e.Pos())
	}
}

func TestSearchKeepsTree(t *testing.T) {
	m, _, _ := newSearch(t, 80)
	m = tkey(t, m, "t")
	before := lines(m)
	m = typed(t, m, "/cat")
	m = tkey(t, m, "esc")
	after := lines(m)
	last := len(before) - 1 // the message row says the search closed
	if strings.Join(after[:last], "\n") != strings.Join(before[:last], "\n") {
		t.Errorf("tree changed:\nbefore\n%s\nafter\n%s", strings.Join(before, "\n"), strings.Join(after, "\n"))
	}
}

func TestSearchNarrowScreen(t *testing.T) {
	m, e, _ := newSearch(t, 40)
	m = typed(t, m, "/cat")
	out := m.Render()
	if !strings.Contains(out, "> the cat sat.") || strings.Contains(out, "|") {
		t.Errorf("results should take the body:\n%s", out)
	}
	for _, l := range lines(m) {
		if w := cellWidth(l); w > 40 {
			t.Errorf("line %q is %d cells", l, w)
		}
	}
	m = tkey(t, m, "enter")
	out = m.Render()
	if e.Pos() != 1 || strings.Contains(out, "> the") || !strings.Contains(out, "/cat 1/3") {
		t.Errorf("after enter pos %d:\n%s", e.Pos(), out)
	}
	m = typed(t, m, "n")
	if e.Pos() != 4 {
		t.Errorf("n on a narrow screen: %d", e.Pos())
	}
}

func TestSearchRenderBounds(t *testing.T) {
	for _, size := range [][2]int{{80, 9}, {61, 3}, {40, 2}, {10, 1}} {
		m, _, _ := newSearch(t, 80)
		m = resize(t, m, size[0], size[1])
		m = typed(t, m, "/cat")
		got := lines(m)
		if len(got) != size[1] {
			t.Errorf("%v: %d lines", size, len(got))
		}
		for _, l := range got {
			if cellWidth(l) > size[0] {
				t.Errorf("%v: line %q too wide", size, l)
			}
		}
	}
}

func TestSearchNarrowCloseAfterEnter(t *testing.T) {
	for _, key := range []string{"esc", "t"} {
		m, e, _ := newSearch(t, 40)
		m = typed(t, m, "/cat")
		m = tkey(t, m, "enter")
		m = tkey(t, m, key)
		want := 1 // the first match; esc keeps it like t
		if e.Pos() != want || strings.Contains(m.Render(), "/cat") {
			t.Errorf("%s: pos %d, want %d with search cleared:\n%s", key, e.Pos(), want, m.Render())
		}
	}
}
