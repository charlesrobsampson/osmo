package tui

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/render"
)

const peekText = `# Alpha

The quick brown fox. Jumped over zebra today. Then it slept.

Second paragraph here. It has two sentences.

# Beta

Beta opens with words. Beta ends soon.
`

var (
	escKey  = tea.KeyPressMsg{Code: tea.KeyEscape}
	downKey = press('j')
	upKey   = press('k')
)

// seek moves the reader to the first occurrence of word.
func seek(t *testing.T, m Model, word string) Model {
	t.Helper()
	for i, w := range m.doc.Words() {
		if w.Text == word {
			m.engine.Seek(i)
			m, _ = send(t, m, tea.WindowSizeMsg{Width: m.width, Height: m.height})
			return m
		}
	}
	t.Fatalf("no word %q", word)
	return m
}

// wordCell finds word in the rendered screen: its row, and the column of its
// pivot letter.
func wordCell(t *testing.T, screen, word string) (row, col int) {
	t.Helper()
	for r, line := range strings.Split(screen, "\n") {
		if i := strings.Index(line, word); i >= 0 {
			return r, utf8.RuneCountInString(line[:i]) + render.PivotIndex(word)
		}
	}
	t.Fatalf("%q not on screen:\n%s", word, screen)
	return 0, 0
}

func TestPeekDoesNotMoveTheWord(t *testing.T) {
	tests := []struct {
		name          string
		word          string
		w, h          int
		tree, color   bool
		presses       string
		wantColumnToo bool
	}{
		{"line, plain", "zebra", 40, 10, false, false, "d", true},
		{"line, color", "zebra", 40, 10, false, true, "d", true},
		{"line, tree open", "zebra", 80, 12, true, false, "d", true},
		{"line, first word", "The", 40, 10, false, false, "d", true},
		{"line, last word", "soon.", 40, 10, false, false, "d", true},
		{"line, narrow", "zebra", 12, 10, false, false, "d", true},
		{"paragraph", "zebra", 40, 10, false, false, "dd", false},
		{"paragraph, color", "zebra", 40, 10, false, true, "dd", false},
		{"section", "zebra", 40, 10, false, false, "ddd", false},
		{"section, tree open", "Second", 80, 15, true, false, "ddd", false},
		{"paragraph, short pane", "zebra", 40, 4, false, false, "dd", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestMD(t, peekText)
			m.opts.Color = tt.color
			m = resize(t, m, tt.w, tt.h)
			if tt.tree {
				m, _ = typeKeys(t, m, "t")
			}
			m = seek(t, m, tt.word)
			before := m.Render()
			pos := m.engine.Pos()
			row, col := wordCell(t, stripSGR(before), tt.word)

			opened, _ := typeKeys(t, m, tt.presses)
			screen := opened.Render()
			if lines := strings.Count(screen, "\n") + 1; lines != tt.h {
				t.Fatalf("peek is %d lines, want %d", lines, tt.h)
			}
			prow, pcol := wordCell(t, stripSGR(screen), tt.word)
			if prow != row {
				t.Errorf("row %d, want %d\n%s", prow, row, screen)
			}
			if tt.wantColumnToo && pcol != col {
				t.Errorf("pivot column %d, want %d\n%s", pcol, col, screen)
			}
			if opened.engine.Pos() != pos {
				t.Errorf("position %d, want %d", opened.engine.Pos(), pos)
			}

			closed, _ := send(t, opened, escKey)
			if got := closed.Render(); got != before {
				t.Errorf("after close:\n%s\nwant:\n%s", got, before)
			}
		})
	}
}

// stripSGR removes color escape sequences.
func stripSGR(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func TestPeekCyclesLevels(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m = resize(t, m, 80, 15)
	m = seek(t, m, "zebra")
	// Each press of d shows one more level, then the cycle starts again.
	tests := []struct {
		level string
		has   []string
		lacks []string
	}{
		{"line", []string{"Jumped over[zebra]today."}, []string{"quick brown", "Then it slept", "Second paragraph"}},
		{"paragraph", []string{"The quick brown fox.", "Then it slept."}, []string{"Second paragraph"}},
		{"section", []string{"The quick brown fox.", "Second paragraph here.", "two sentences."}, []string{"Beta opens"}},
		{"line again", []string{"Jumped over[zebra]today."}, []string{"quick brown", "Second paragraph"}},
	}
	for _, tt := range tests {
		m, _ = typeKeys(t, m, "d")
		s := m.Render()
		for _, h := range tt.has {
			if !strings.Contains(s, h) {
				t.Errorf("%s: screen lacks %q:\n%s", tt.level, h, s)
			}
		}
		for _, h := range tt.lacks {
			if strings.Contains(s, h) {
				t.Errorf("%s: screen has %q:\n%s", tt.level, h, s)
			}
		}
	}
}

func TestPeekWithoutHeadingsHasNoSectionLevel(t *testing.T) {
	m, _, _ := newTest(t, "One two three.\n\nFour five six.\n\nSeven eight.\n")
	m = resize(t, m, 40, 11)
	m, _ = typeKeys(t, m, "ddd") // line, paragraph, line
	s := m.Render()
	if strings.Contains(s, "Seven") || strings.Contains(s, "Four") {
		t.Errorf("third d should be back at the line:\n%s", s)
	}
}

func TestPeekScrolling(t *testing.T) {
	text := "# T\n\nAlpha one. Alpha two.\n\nBeta one. Beta two.\n\nGamma one. Gamma two.\n"
	tests := []struct {
		name    string
		keys    string
		wantRow string // what the fixed row holds after the keys
	}{
		{"section: j goes down a line, a blank one first", "ddd" + "j", ""},
		{"section: jj reaches the next paragraph", "ddd" + "jj", "Beta one. Beta two."},
		{"section: k at the top stops", "ddd" + "kkkk", "T"},
		{"section: j at the bottom stops", "ddd" + "jjjjjjjj", "Gamma one. Gamma two."},
		{"section: l steps a sentence", "ddd" + "ll", "Beta one. Beta two."},
		{"section: h at the first sentence stops", "ddd" + "hhh", "T"},
		{"paragraph: l stops at the paragraph's end", "dd" + "llll", "Alpha one. Alpha two."},
		{"paragraph: h stops at the paragraph's start", "dd" + "hhhh", "Alpha one. Alpha two."},
		{"line: l shows the next sentence", "d" + "ll", "Beta one."},
		{"line: h shows the previous sentence", "d" + "llll" + "h", "Beta two."},
		{"line: j and k do nothing", "d" + "jk", "Alpha one."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestMD(t, text)
			m.engine.Seek(2) // "one." of the first paragraph
			m, _ = typeKeys(t, m, tt.keys)
			lines := strings.Split(m.Render(), "\n")
			row := strings.Join(strings.Fields(strings.NewReplacer("[", " ", "]", " ").Replace(lines[3])), " ")
			if row != tt.wantRow {
				t.Errorf("fixed row = %q, want %q\n%s", row, tt.wantRow, m.Render())
			}
		})
	}
}

func TestPeekClosingKeys(t *testing.T) {
	for _, tt := range []struct {
		name string
		key  tea.Msg
	}{
		{"D", press('D')},
		{"esc", escKey},
		{"space", space},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, _, _ := newTestMD(t, peekText)
			m = seek(t, m, "zebra")
			before := m.Render()
			m, _ = typeKeys(t, m, "dd")
			m, cmd := send(t, m, tt.key)
			if cmd != nil || m.Playing() {
				t.Error("closing must not start play")
			}
			if m.Render() != before {
				t.Errorf("not back at the reader:\n%s", m.Render())
			}
			m, _ = send(t, m, press('D')) // closed: nothing happens
			if m.Render() != before {
				t.Error("D with peek closed changed the screen")
			}
		})
	}
}

func TestPeekPausesAndHoldsTheReader(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m, _ = send(t, m, space)
	if !m.Playing() {
		t.Fatal("not playing")
	}
	gen, pos := m.gen, m.engine.Pos()
	m, _ = send(t, m, press('d'))
	if m.Playing() {
		t.Fatal("peek must pause")
	}
	m, _ = send(t, m, advanceMsg{gen: gen, pos: pos + 1})
	if m.Playing() || m.engine.Pos() != pos {
		t.Errorf("a late advance moved the reader: pos %d playing %v", m.engine.Pos(), m.Playing())
	}
}

func TestPeekKeysThatAreNotPeeks(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m, _ = typeKeys(t, m, "df")
	if got := m.engine.Config().WPM; got != 85 {
		t.Errorf("f in peek: wpm %d, want 85", got)
	}
	_, cmd := send(t, m, press('q'))
	if cmd == nil {
		t.Error("q in peek must quit")
	}
}

func TestPeekFollowsReaderJumps(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m = resize(t, m, 60, 15)
	m, _ = typeKeys(t, m, "dd")
	m, _ = typeKeys(t, m, "G")
	if s := m.Render(); !strings.Contains(s, "soon.") {
		t.Errorf("peek did not follow G:\n%s", s)
	}
}

func TestPeekPlainMarker(t *testing.T) {
	m, _, _ := newTestMD(t, peekText)
	m = resize(t, m, 60, 15)
	m = seek(t, m, "zebra")
	for _, level := range []string{"d", "dd", "ddd"} {
		p, _ := typeKeys(t, m, level)
		s := p.Render()
		if strings.Contains(s, "\x1b") {
			t.Errorf("%s: escape codes without color", level)
		}
		if !strings.Contains(s, "[zebra]") {
			t.Errorf("%s: word not marked:\n%s", level, s)
		}
	}
	m.opts.Color = true
	p, _ := typeKeys(t, m, "dd")
	if s := p.Render(); !strings.Contains(s, "\x1b[7m") || strings.Contains(s, "[zebra]") {
		t.Errorf("color: want reverse video and no brackets:\n%q", s)
	}
}

func TestPeekMarkerAtWrapEdges(t *testing.T) {
	for w := 6; w <= 40; w++ {
		for _, presses := range []string{"dd", "ddd"} {
			m, _, _ := newTestMD(t, peekText)
			m = resize(t, m, w, 15)
			m = seek(t, m, "zebra")
			m, _ = typeKeys(t, m, presses)
			s := m.Render()
			if strings.Count(s, "[") != 1 || strings.Count(s, "]") != 1 {
				t.Fatalf("width %d %s: want one [ and one ]:\n%s", w, presses, s)
			}
		}
	}
}

func TestPeekFitsAnySize(t *testing.T) {
	texts := map[string]string{"empty": "", "one": "word", "wide": "日本語 のテキスト です。 ああ。\n\nもう一つ。"}
	for name, text := range texts {
		for _, size := range [][2]int{{1, 1}, {2, 2}, {3, 3}, {5, 4}, {10, 2}, {40, 1}, {80, 24}} {
			for _, presses := range []string{"d", "dd", "ddd", "ddjjjllhh"} {
				m, _, _ := newTestMD(t, text)
				m = resize(t, m, size[0], size[1])
				m, _ = typeKeys(t, m, presses)
				lines := strings.Split(m.Render(), "\n")
				if len(lines) != size[1] {
					t.Fatalf("%s %v %s: %d lines", name, size, presses, len(lines))
				}
				for _, l := range lines {
					if w := cellWidth(stripSGR(l)); w > size[0] {
						t.Fatalf("%s %v %s: line %q is %d cells", name, size, presses, l, w)
					}
				}
			}
		}
	}
}

func BenchmarkPeekOpenLargeSection(b *testing.B) {
	var text strings.Builder
	text.WriteString("# Big\n\n")
	for i := 0; i < 20000; i++ {
		text.WriteString("The quick brown fox jumps over the lazy dog. ")
		if i%20 == 19 {
			text.WriteString("\n\n")
		}
	}
	m, _, _ := newTestMD(b, text.String())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p, _ := m.Update(press('d'))
		p, _ = p.Update(press('d'))
		p, _ = p.Update(press('d'))
		_ = p.(Model).Render()
	}
}

func TestPeekAndSearchDoNotOverlap(t *testing.T) {
	last := func(m Model) string { l := lines(m); return l[len(l)-1] }

	t.Run("slash closes peek and opens the prompt", func(t *testing.T) {
		m, _, _ := newSearch(t, 80)
		m = typed(t, m, "d")
		if s := m.Render(); !strings.Contains(s, "[the]") {
			t.Fatalf("peek not open:\n%s", s)
		}
		m = typed(t, m, "/")
		if got := last(m); !strings.HasPrefix(got, "/_") {
			t.Errorf("status row = %q, want the search prompt", got)
		}
		if strings.Contains(m.Render(), "[the]") {
			t.Errorf("peek still on screen under the prompt:\n%s", m.Render())
		}
		m = typed(t, m, "d")
		if got := last(m); !strings.HasPrefix(got, "/d_") {
			t.Errorf("d in the prompt is text: status row = %q", got)
		}
		if strings.Contains(m.Render(), "[") {
			t.Errorf("d in the prompt opened peek:\n%s", m.Render())
		}
	})

	t.Run("peek beside kept results", func(t *testing.T) {
		m, e, _ := newSearch(t, 80)
		m = typed(t, m, "/cat")
		m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
		m = typed(t, m, "d")
		s := m.Render()
		if !strings.Contains(s, "[cat]") || !strings.Contains(s, "cat sat.") {
			t.Fatalf("want peek in the reader area and the results beside it:\n%s", s)
		}
		if prow, _ := wordCell(t, s, "[cat]"); prow != wordRow(8) {
			t.Errorf("word on row %d, want the reader's row %d", prow, wordRow(8))
		}
		m = typed(t, m, "n")
		if s := m.Render(); !strings.Contains(s, "[Cat]") {
			t.Errorf("peek did not follow n:\n%s", s)
		}
		m, _ = send(t, m, escKey) // closes peek only
		if s := m.Render(); strings.Contains(s, "[") || !strings.Contains(s, "cat sat.") {
			t.Errorf("first esc should close peek and keep the results:\n%s", s)
		}
		m, _ = send(t, m, escKey) // now the search
		if s := m.Render(); strings.Contains(s, "cat sat.") {
			t.Errorf("second esc should close the search:\n%s", s)
		}
		if s := m.Render(); e.Pos() != 4 || !strings.Contains(s, "search closed, staying here") {
			t.Errorf("second esc should stay at the match (pos %d, want 4) and say so:\n%s", e.Pos(), s)
		}
	})

	t.Run("narrow screen", func(t *testing.T) {
		m, _, _ := newSearch(t, 40)
		m = typed(t, m, "/cat")
		m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
		m = typed(t, m, "d")
		if lines := strings.Count(m.Render(), "\n") + 1; lines != 10 {
			t.Errorf("%d lines, want 10", lines)
		}
		if !strings.Contains(m.Render(), "[cat]") {
			t.Errorf("peek not shown:\n%s", m.Render())
		}
	})
}

func TestPeekKeepsTheWordOnItsRowAcrossResizes(t *testing.T) {
	long := strings.Repeat("filler words pad this sentence out so lines wrap. ", 6)
	text := "# Alpha\n\n" + long + "Then the target word arrives here. " + long + "\n\n" + long + "\n\n# Beta\n\nBeta text.\n"
	sizes := [][2]int{{40, 10}, {20, 7}, {80, 24}, {12, 4}, {60, 15}, {40, 10}}
	for _, presses := range []string{"d", "dd", "ddd"} {
		for _, tree := range []bool{false, true} {
			m, _, _ := newTestMD(t, text)
			m = resize(t, m, 80, 24)
			if tree {
				m = typed(t, m, "t")
			}
			m = seek(t, m, "target")
			m = typed(t, m, presses)
			for _, sz := range sizes {
				m = resize(t, m, sz[0], sz[1])
				rows := m.height - m.statusRows()
				row, _ := wordCell(t, stripSGR(m.Render()), "target")
				if row != wordRow(rows) {
					t.Fatalf("%s tree=%v after %dx%d: word on row %d, reader draws it on %d\n%s",
						presses, tree, sz[0], sz[1], row, wordRow(rows), m.Render())
				}
			}
		}
	}
}
