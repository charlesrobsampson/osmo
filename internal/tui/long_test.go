package tui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/render"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

const (
	longPath = "/usr/local/share/doc/osmo/readme.txt"
	longText = "see " + longPath + " now"
)

var longParts = []string{"/usr/", "local/", "share/", "doc/", "osmo/", "readme.", "txt"}

func newLong(t testing.TB, text string, opts Options) (Model, *timing.Engine, *timing.FakeClock) {
	t.Helper()
	d, err := doc.ParseText(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	e := timing.New(d, cfg, clk)
	opts.Clock = clk
	next, _ := New(d, e, opts).Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	return next.(Model), e, clk
}

// playSteps lets the reader play n waits, each finished by the fake clock, and
// returns the word row and the engine's part after each.
func playSteps(t *testing.T, m Model, clk *timing.FakeClock, n int) (Model, []string) {
	t.Helper()
	m, cmd := send(t, m, space)
	var rows []string
	for i := 0; i < n; i++ {
		msg := finish(t, cmd, clk, i+1, 10*time.Second)
		m, cmd = send(t, m, msg)
		rows = append(rows, strings.TrimRight(screenLines(m)[wordRow(8)], " "))
	}
	return m, rows
}

func TestLongTickerShowsTheWholeTokenAndMarksThePart(t *testing.T) {
	m, e, clk := newLong(t, longText, Options{})
	m = resize(t, seek(t, m, longPath), 80, 10) // wide enough for the whole token either side of the pivot
	if row := screenLines(m)[wordRow(8)]; !strings.Contains(row, "[/usr/]local/share/doc/osmo/readme.txt") {
		t.Fatalf("first part: %q", row)
	}
	m, rows := playSteps(t, m, clk, len(longParts)-1)
	for i, row := range rows {
		part := longParts[i+1]
		marked := strings.Join(longParts[:i+1], "") + "[" + part + "]" + strings.Join(longParts[i+2:], "")
		if !strings.Contains(row, marked) {
			t.Errorf("step %d: %q does not hold %q", i+1, row, marked)
		}
		if _, col := wordCell(t, row, "["+part+"]"); col != render.PivotColumn(80) {
			t.Errorf("step %d: pivot of %q at column %d, want %d", i+1, part, col, render.PivotColumn(80))
		}
		if e.Pos() != 1 {
			t.Errorf("step %d: position %d, a part is not a position", i+1, e.Pos())
		}
	}
	if got := screenLines(m)[wordRow(8)]; !strings.Contains(got, "[txt]") {
		t.Errorf("last part: %q", got)
	}
}

func TestLongTickerLeavesTheTokenAfterItsLastPart(t *testing.T) {
	m, e, clk := newLong(t, longText, Options{})
	m = seek(t, m, longPath)
	m, _ = playSteps(t, m, clk, len(longParts))
	if e.Pos() != 2 || e.Part() != 0 {
		t.Errorf("position %d part %d, want the next word", e.Pos(), e.Part())
	}
}

func TestLongSplitFlashesEachPartAsAWord(t *testing.T) {
	m, _, clk := newLong(t, longText, Options{Long: LongSplit})
	m = seek(t, m, longPath)
	m, rows := playSteps(t, m, clk, len(longParts)-1)
	for i, row := range rows {
		part := longParts[i+1]
		if strings.TrimSpace(row) != part {
			t.Errorf("step %d: %q, want only %q", i+1, row, part)
		}
		if _, col := wordCell(t, row, part); col != render.PivotColumn(40) {
			t.Errorf("step %d: pivot at column %d", i+1, col)
		}
	}
	if screen := m.Render(); !strings.Contains(screen, "|") {
		t.Errorf("no guide marks:\n%s", screen)
	}
}

func TestLongWholeIsOneFlashAndTheWindowReachesTheEnd(t *testing.T) {
	m, e, clk := newLong(t, longText, Options{Long: LongWhole})
	m = seek(t, m, longPath)
	if e.Config().PartLen != 0 {
		t.Fatalf("PartLen = %d in whole", e.Config().PartLen)
	}
	row := func() string { return screenLines(m)[wordRow(8)] }
	if got := row(); !strings.HasSuffix(strings.TrimRight(got, " "), "…") {
		t.Fatalf("the token fits 40 cells at the pivot? %q", got)
	}
	for i := 0; i < 5 && !strings.HasSuffix(strings.TrimRight(row(), " "), "txt"); i++ {
		m, _ = send(t, m, press('>'))
	}
	if got := strings.TrimRight(row(), " "); !strings.HasSuffix(got, "readme.txt") {
		t.Errorf("the end of the token is out of reach: %q", got)
	}
	for i := 0; i < 5; i++ {
		m, _ = send(t, m, press('<'))
	}
	if got := row(); !strings.Contains(got, "usr/local") || strings.HasPrefix(got, "…") {
		t.Errorf("window did not come back: %q", got)
	}

	m, _ = playSteps(t, m, clk, 1)
	if e.Pos() != 2 {
		t.Errorf("position %d after one wait, want the next word", e.Pos())
	}
}

func TestLongWholeWindowResetsOnTheNextWord(t *testing.T) {
	m, e, _ := newLong(t, longText, Options{Long: LongWhole})
	m = seek(t, m, longPath)
	m, _ = send(t, m, press('>'))
	e.Seek(0)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	e.Seek(1)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 40, Height: 10})
	if got := screenLines(m)[wordRow(8)]; !strings.Contains(got, "usr/local") {
		t.Errorf("the window kept its shift on a new visit: %q", got)
	}
}

func TestWindowKeysDoNothingOutsideWhole(t *testing.T) {
	for _, mode := range []Long{LongTicker, LongSplit} {
		m, _, _ := newLong(t, longText, Options{Long: mode})
		m = seek(t, m, longPath)
		before := m.Render()
		m, _ = send(t, m, press('>'))
		if m.Render() != before {
			t.Errorf("mode %d: > changed the screen", mode)
		}
	}
}

func TestLongKeyCyclesTickerSplitWholeAndKeepsThePlace(t *testing.T) {
	m, e, _ := newLong(t, longText, Options{})
	m = seek(t, m, longPath)
	want := []struct {
		partLen int
		row     string
	}{
		{14, "[/usr/]local/share"}, // ticker
		{14, ""},                   // split: only the part
		{0, "usr/local"},           // whole
		{14, "[/usr/]local/share"}, // back to ticker
	}
	for i, w := range want {
		row := strings.TrimSpace(screenLines(m)[wordRow(8)])
		if e.Config().PartLen != w.partLen || !strings.Contains(row, w.row) || (w.row == "" && row != "/usr/") {
			t.Errorf("press %d: PartLen %d, row %q", i, e.Config().PartLen, row)
		}
		if e.Pos() != 1 {
			t.Errorf("press %d: position %d", i, e.Pos())
		}
		m, _ = send(t, m, press('L'))
	}
}

func TestLongKeyWhilePlayingKeepsPlaying(t *testing.T) {
	m, e, _ := newLong(t, longText, Options{})
	m = seek(t, m, longPath)
	m, _ = send(t, m, space)
	for i := 0; i < 3; i++ {
		m, _ = send(t, m, press('L'))
	}
	if !m.Playing() || e.Pos() != 1 {
		t.Errorf("playing %v at %d", m.Playing(), e.Pos())
	}
}

func TestLongOnlyAppliesInThePivotReadMode(t *testing.T) {
	m, e, _ := newLong(t, longText, Options{})
	m, _ = send(t, m, press('r'))
	if e.Config().PartLen != 0 {
		t.Errorf("PartLen %d in ticker read mode", e.Config().PartLen)
	}
	for range int(modes) - 1 {
		m, _ = send(t, m, press('r'))
	}
	if e.Config().PartLen != 14 {
		t.Errorf("PartLen %d back in pivot", e.Config().PartLen)
	}
}

func TestLongLenSetsWhereATokenSplits(t *testing.T) {
	m, _, _ := newLong(t, "see abcdefghijkl now", Options{LongLen: 8})
	m = seek(t, m, "abcdefghijkl")
	if got := screenLines(m)[wordRow(8)]; !strings.Contains(got, "[abcdef]ghijkl") {
		t.Errorf("a 12-letter word at limit 8: %q", got)
	}
	m, _, _ = newLong(t, "see abcdefghijkl now", Options{})
	m = seek(t, m, "abcdefghijkl")
	if got := strings.TrimSpace(screenLines(m)[wordRow(8)]); got != "abcdefghijkl" {
		t.Errorf("under the default limit: %q", got)
	}
}

func TestOrdinaryWordsAreNeverSplitOrMarked(t *testing.T) {
	m, _, _ := newLong(t, "and/or well-known e.g. it's 3.14 done", Options{})
	for _, w := range m.doc.Words {
		m = seek(t, m, w.Text)
		if got := strings.TrimSpace(screenLines(m)[wordRow(8)]); got != w.Text {
			t.Errorf("%q drawn as %q", w.Text, got)
		}
	}
}

func TestLongTickerWithColorHasNoBrackets(t *testing.T) {
	m, _, _ := newLong(t, longText, Options{Color: true})
	m = seek(t, m, longPath)
	row := screenLines(m)[wordRow(8)]
	if strings.Contains(sgr.ReplaceAllString(row, ""), "[") || !strings.Contains(row, "\x1b[") {
		t.Errorf("colored row %q", row)
	}
}

func TestParseLong(t *testing.T) {
	for _, c := range []struct {
		in   string
		want Long
		ok   bool
	}{{"ticker", LongTicker, true}, {"split", LongSplit, true}, {"whole", LongWhole, true}, {"", 0, false}, {"Ticker", 0, false}, {"cut", 0, false}} {
		got, err := ParseLong(c.in)
		if (err == nil) != c.ok || (c.ok && got != c.want) {
			t.Errorf("ParseLong(%q) = %v, %v", c.in, got, err)
		}
	}
}

func TestLongGolden(t *testing.T) {
	for _, mode := range []Long{LongTicker, LongSplit, LongWhole} {
		var b strings.Builder
		for _, width := range []int{40, 21} {
			for _, color := range []bool{false, true} {
				m, e, clk := newLong(t, longText, Options{Long: mode, Color: color})
				m = seek(t, m, longPath)
				m = resize(t, m, width, 10)
				fmt.Fprintf(&b, "%s @%d color=%v\n", mode, width, color)
				frame := func(label string) {
					fmt.Fprintf(&b, "-- %s\n%s\n", label, strings.ReplaceAll(m.Render(), "\x1b", "ESC"))
				}
				frame("start")
				if mode == LongWhole {
					for i := 1; i <= 3; i++ {
						m, _ = send(t, m, press('>'))
						frame(fmt.Sprintf("window right %d", i))
					}
					continue
				}
				m, cmd := send(t, m, space)
				for i := 1; i < len(longParts); i++ {
					m, cmd = send(t, m, finish(t, cmd, clk, i, 10*time.Second))
					frame(fmt.Sprintf("part %d", i))
				}
				_ = e
			}
		}
		golden(t, "testdata/long_"+mode.String()+".golden", b.String())
	}
}

func TestLongKeyNamesTheNewSettingOnTheStatusRow(t *testing.T) {
	tests := []struct {
		start Long
		want  string
	}{
		{LongTicker, "long words: split (each part as its own word), " + "e.g. " + longExample},
		{LongSplit, "long words: whole (one flash; < > slide the view along a word wider than the screen), " + "e.g. " + longExample},
		{LongWhole, "long words: ticker (the whole token on a line, the part being read marked), " + "e.g. " + longExample},
	}
	for _, tt := range tests {
		for _, color := range []bool{false, true} {
			m, _, _ := newLong(t, longText, Options{Long: tt.start, Color: color})
			m = resize(t, m, 120, 10)
			m, _ = send(t, m, press('L'))
			if got := sgr.ReplaceAllString(statusRow(m), ""); got != tt.want {
				t.Errorf("from %v, color %v: status %q, want %q", tt.start, color, got, tt.want)
			}
		}
	}
}

func TestLongNoteClearsOnTheNextKey(t *testing.T) {
	m, _, _ := newLong(t, longText, Options{})
	m = resize(t, m, 120, 10)
	m, _ = send(t, m, press('L'))
	m, _ = send(t, m, press('x'))
	if got := statusRow(m); strings.Contains(got, "long words") {
		t.Errorf("status still %q", got)
	}
}

func TestLongNoteIsCutToTheWidth(t *testing.T) {
	for _, width := range []int{10, 20, 40, 60} {
		m, _, _ := newLong(t, longText, Options{})
		m = resize(t, m, width, 10)
		m, _ = send(t, m, press('L'))
		got := statusRow(m)
		if w := cond.StringWidth(got); w > width || !strings.HasSuffix(got, "…") {
			t.Errorf("width %d: %q is %d cells and does not end in the ellipsis", width, got, w)
		}
	}
}

func TestLongWholeHintsToSlideOnlyForACutWord(t *testing.T) {
	tests := []struct {
		name  string
		long  Long
		word  string
		color bool
		hint  bool
	}{
		{"cut word", LongWhole, longPath, false, true},
		{"cut word in color", LongWhole, longPath, true, true},
		{"word that fits", LongWhole, "see", false, false},
		{"ticker", LongTicker, longPath, false, false},
		{"split", LongSplit, longPath, false, false},
	}
	for _, tt := range tests {
		m, _, _ := newLong(t, longText, Options{Long: tt.long, Color: tt.color})
		m = seek(t, m, tt.word)
		got := strings.Contains(sgr.ReplaceAllString(statusRow(m), ""), "< > slide")
		if got != tt.hint {
			t.Errorf("%s: hint %v, want %v; status %q", tt.name, got, tt.hint, statusRow(m))
		}
	}
}

func TestLongWholeHintStillShowsAfterSlidingAndGoesWithTheNote(t *testing.T) {
	m, _, _ := newLong(t, longText, Options{Long: LongWhole})
	m = seek(t, m, longPath)
	m, _ = send(t, m, press('>'))
	if got := statusRow(m); got != "< > slide" {
		t.Errorf("after sliding: %q", got)
	}
}
