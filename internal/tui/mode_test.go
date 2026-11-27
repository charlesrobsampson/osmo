package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/render"
)

func screenLines(m Model) []string { return strings.Split(m.Render(), "\n") }

// withoutNote is the screen without the last row, where a mode key's note
// replaces the progress row until the next key.
func withoutNote(m Model) string {
	lines := screenLines(m)
	return strings.Join(lines[:len(lines)-1], "\n")
}

func TestModeKeyCyclesPivotTickerScrollPage(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	m = seek(t, m, "brown")
	pivot := withoutNote(m)
	rowOf := func(m Model) string { return screenLines(m)[wordRow(8)] }

	if !strings.Contains(rowOf(m), "brown") || strings.Contains(pivot, "[") {
		t.Fatalf("pivot mode is not the plain word:\n%s", pivot)
	}
	m, _ = send(t, m, press('r'))
	if got := rowOf(m); !strings.Contains(got, "The quick[brown]fox. Jumped") {
		t.Errorf("ticker row = %q", got)
	}
	m, _ = send(t, m, press('r'))
	if got := m.Render(); !strings.Contains(screenLines(m)[wordRow(8)], "— brown —") || strings.Contains(got, "quick brown") {
		t.Errorf("scroll mode is not the word between dashes with its neighbours a row each:\n%s", got)
	}
	m, _ = send(t, m, press('r'))
	if got := m.Render(); !strings.Contains(screenLines(m)[wordRow(8)], "quick[brown]fox.") {
		t.Errorf("page mode is not the wrapped text with the word marked:\n%s", got)
	}
	m, _ = send(t, m, press('r'))
	if got := withoutNote(m); got != pivot {
		t.Errorf("a full cycle did not come back to pivot:\n%s", got)
	}
}

func TestModesKeepThePlaceAndThePivotColumn(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	m = seek(t, m, "brown")
	pos := e.Pos()
	for i := 0; i <= int(modes); i++ {
		if got := e.Pos(); got != pos {
			t.Fatalf("after %d presses the position is %d, want %d", i, got, pos)
		}
		row, col := wordCell(t, m.Render(), "brown")
		if row != wordRow(8) || (m.mode != modePage && col != render.PivotColumn(40)) {
			t.Errorf("mode %d: word at row %d col %d", m.mode, row, col)
		}
		m, _ = send(t, m, press('r'))
	}
}

func TestModesKeepThePlaceWhilePlaying(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	m, _ = send(t, m, space)
	if !m.playing {
		t.Fatal("not playing")
	}
	pos := e.Pos()
	for range int(modes) {
		m, _ = send(t, m, press('r'))
	}
	if e.Pos() != pos || !m.playing {
		t.Errorf("position %d playing %v, want %d and playing", e.Pos(), m.playing, pos)
	}
}

func TestTickerAtTheEdgesOfTheDocument(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	m, _ = send(t, m, press('r'))
	if got := screenLines(m)[wordRow(8)]; !strings.Contains(got, "[#]Alpha The quick") || strings.Contains(got, "…") {
		t.Errorf("first word: %q", got)
	}
	e.Seek(m.doc.WordCount() - 1)
	if got := screenLines(m)[wordRow(8)]; !strings.Contains(got, "Beta ends[soon.]") || strings.TrimSpace(got[strings.Index(got, "]")+1:]) != "" {
		t.Errorf("last word: %q", got)
	}
}

func TestScrollAtTheEdgesOfTheDocument(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	m, _ = send(t, m, press('r'))
	m, _ = send(t, m, press('r'))
	at := wordRow(8)
	lines := screenLines(m)
	for _, l := range lines[:at] {
		if strings.TrimSpace(l) != "" {
			t.Errorf("text above the first word: %q", l)
		}
	}
	for i, want := range []string{"— # —", "Alpha", "The", "quick"} {
		if !strings.Contains(lines[at+i], want) {
			t.Errorf("row %d of the start of the document is %q, want %q", i, lines[at+i], want)
		}
	}
	e.Seek(m.doc.WordCount() - 1)
	lines = screenLines(m)
	if !strings.Contains(lines[at], "— soon. —") || !strings.Contains(lines[at-1], "ends") {
		t.Errorf("end of document:\n%s", m.Render())
	}
	for _, l := range lines[at+1 : len(lines)-m.statusRows()] {
		if strings.TrimSpace(l) != "" {
			t.Errorf("text below the last word: %q", l)
		}
	}
}

func TestScrollRunsOnAcrossParagraphs(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	m = seek(t, m, "Second")
	m, _ = send(t, m, press('r'))
	m, _ = send(t, m, press('r'))
	lines := screenLines(m)
	at := wordRow(8)
	if !strings.Contains(lines[at], "— Second —") {
		t.Fatalf("current word:\n%s", m.Render())
	}
	if !strings.Contains(lines[at-1], "slept.") || !strings.Contains(lines[at+1], "paragraph") {
		t.Errorf("neighbours are not the words around it, paragraph break or not:\n%s", m.Render())
	}
}

func TestScrollFollowsThePosition(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	m = seek(t, m, "quick")
	m, _ = send(t, m, press('r'))
	m, _ = send(t, m, press('r'))
	before := m.Render()
	e.Seek(e.Pos() + 1)
	if after := m.Render(); after == before || !strings.Contains(after, "— brown —") {
		t.Errorf("the words did not scroll by one:\n%s\n--- was\n%s", after, before)
	}
}

func TestPageAtTheEdgesOfTheDocument(t *testing.T) {
	m, e, _ := newTest(t, peekText)
	for range 3 {
		m, _ = send(t, m, press('r'))
	}
	at := wordRow(8)
	lines := screenLines(m)
	for _, l := range lines[:at] {
		if strings.TrimSpace(l) != "" {
			t.Errorf("text above the first line: %q", l)
		}
	}
	if !strings.Contains(lines[at], "[#]Alpha") || !strings.Contains(lines[at+2], "The quick brown fox.") {
		t.Errorf("start of document:\n%s", m.Render())
	}
	e.Seek(m.doc.WordCount() - 1)
	lines = screenLines(m)
	if !strings.Contains(lines[at], "ends[soon.]") {
		t.Errorf("end of document:\n%s", m.Render())
	}
	for _, l := range lines[at+1 : len(lines)-m.statusRows()] {
		if strings.TrimSpace(l) != "" {
			t.Errorf("text below the last line: %q", l)
		}
	}
}

func TestPageShowsLinesOfNeighbouringParagraphs(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	m = seek(t, m, "Second")
	for range 3 {
		m, _ = send(t, m, press('r'))
	}
	lines := screenLines(m)
	at := wordRow(8)
	if !strings.Contains(lines[at], "[Second]paragraph here.") {
		t.Fatalf("current line:\n%s", m.Render())
	}
	if !strings.Contains(lines[at-2], "Then it slept.") || strings.TrimSpace(lines[at-1]) != "" {
		t.Errorf("paragraph before:\n%s", m.Render())
	}
}

func TestTickerGuideAboveAndBelow(t *testing.T) {
	for _, color := range []bool{false, true} {
		for _, height := range []int{1, 2, 3, 4, 5, 8, 24, 30} {
			m, _, _ := newTest(t, peekText)
			m.opts.Color = color
			m = seek(t, m, "brown")
			m, _ = send(t, m, press('r'))
			lines := m.reader(height, 40)
			at := wordRow(height)
			if !strings.Contains(stripSGR(lines[at]), "brown") {
				t.Fatalf("color=%v h=%d: word not on its row:\n%s", color, height, strings.Join(lines, "\n"))
			}
			guided := 0
			for i, l := range lines {
				if i == at || strings.TrimSpace(stripSGR(l)) == "" {
					continue
				}
				if col := strings.Index(stripSGR(l), "|"); col != render.PivotColumn(40) {
					t.Errorf("color=%v h=%d: guide at column %d: %q", color, height, col, l)
				}
				guided++
			}
			want := guideRow(m)
			switch {
			case height < 3 && guided != 0:
				t.Errorf("color=%v h=%d: %d guide rows, want none", color, height, guided)
			case height >= 3 && (guided != 2 ||
				strings.TrimRight(lines[at-1], " ") != strings.TrimRight(want, " ") ||
				strings.TrimRight(lines[at+1], " ") != strings.TrimRight(want, " ")):
				t.Errorf("color=%v h=%d: want guide above and below the word:\n%s", color, height, strings.Join(lines, "\n"))
			}
		}
	}
}

func TestModesInColor(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	m.opts.Color = true
	m = seek(t, m, "brown")
	for _, name := range []string{"ticker", "scroll", "page"} {
		m, _ = send(t, m, press('r'))
		got := m.Render()
		if !strings.Contains(got, "\x1b[1;31m") || strings.Contains(got, "[brown]") {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPeekStaysOnTopOfTheMode(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	m = seek(t, m, "brown")
	m, _ = send(t, m, press('d'))
	peeked := withoutNote(m)
	m, _ = send(t, m, press('r'))
	if got := withoutNote(m); got != peeked {
		t.Errorf("changing mode under peek changed the screen:\n%s\n--- was\n%s", got, peeked)
	}
	m, _ = send(t, m, press('D'))
	if !strings.Contains(screenLines(m)[wordRow(8)], "[brown]") {
		t.Errorf("after peek the ticker is back:\n%s", m.Render())
	}
}

func TestModesFitAnySize(t *testing.T) {
	sizes := [][2]int{{1, 1}, {2, 2}, {5, 3}, {12, 4}, {40, 9}, {80, 30}}
	for h := 1; h <= 30; h++ {
		sizes = append(sizes, [2]int{21, h})
	}
	for _, text := range []string{peekText, "one", ""} {
		m2, _, _ := newTest(t, text)
		for _, color := range []bool{false, true} {
			m2.opts.Color = color
			for i := 0; i < int(modes); i++ {
				for _, size := range sizes {
					next, _ := send(t, m2, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
					lines := screenLines(next)
					if len(lines) != size[1] {
						t.Fatalf("mode %d %v: %d lines", next.mode, size, len(lines))
					}
					for _, l := range lines {
						if w := cellWidth(stripSGR(l)); w > size[0] {
							t.Fatalf("mode %d %v: line of %d cells %q", next.mode, size, w, l)
						}
					}
				}
				m2, _ = send(t, m2, press('r'))
			}
		}
	}
}

func TestModesGolden(t *testing.T) {
	var b strings.Builder
	for _, color := range []bool{false, true} {
		for _, word := range []string{"Alpha", "brown", "Second", "soon."} {
			m, _, _ := newTest(t, peekText)
			m.opts.Color = color
			m = seek(t, m, word)
			for _, mode := range []string{"pivot", "ticker", "scroll", "page"} {
				fmt.Fprintf(&b, "%s at %q color=%v\n", mode, word, color)
				for _, l := range screenLines(m) {
					fmt.Fprintf(&b, "|%s|\n", strings.ReplaceAll(l, "\x1b", "ESC"))
				}
				m, _ = send(t, m, press('r'))
			}
		}
	}
	golden(t, "testdata/modes.golden", b.String())
}

func guideRow(m Model) string {
	top, _, _ := render.PivotLines("", 40, m.style())
	return top
}

func TestModeBackKeyReversesTheModeKey(t *testing.T) {
	names := []string{"pivot", "ticker", "scroll", "page"}
	for start, name := range names {
		t.Run("from "+name, func(t *testing.T) {
			m, _, _ := newTest(t, peekText)
			m = seek(t, m, "brown")
			for range start {
				m, _ = send(t, m, press('r'))
			}
			was := withoutNote(m)
			m, _ = send(t, m, press('r'))
			m, _ = send(t, m, press('R'))
			if got := withoutNote(m); got != was {
				t.Errorf("r then R did not return to %s:\n%s\n--- was\n%s", name, got, was)
			}
		})
	}
}

func TestModeBackWrapsFromPivotToPage(t *testing.T) {
	m, _, _ := newTest(t, peekText)
	m = seek(t, m, "brown")
	m, _ = send(t, m, press('R'))
	if got := screenLines(m)[wordRow(8)]; !strings.Contains(got, "quick[brown]fox.") {
		t.Errorf("R from pivot is not page mode: %q", got)
	}
	m, _ = send(t, m, press('r'))
	if got := screenLines(m)[wordRow(8)]; strings.Contains(got, "[") || strings.Contains(got, "—") {
		t.Errorf("r from page is not pivot: %q", got)
	}
}

func TestModeKeysSayTheNewModeUntilTheNextKey(t *testing.T) {
	for _, tc := range []struct {
		key  rune
		want string
	}{{'r', "mode: ticker"}, {'R', "mode: page"}} {
		m, _, _ := newTest(t, peekText)
		m, _ = send(t, m, press(tc.key))
		if got := m.Render(); !strings.Contains(got, tc.want) {
			t.Errorf("after %c, no %q on screen:\n%s", tc.key, tc.want, got)
		}
		m, _ = send(t, m, press('j'))
		if got := m.Render(); strings.Contains(got, "mode:") {
			t.Errorf("the mode note stayed after another key:\n%s", got)
		}
	}
}
