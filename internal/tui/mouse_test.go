package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

func mouseModel(t *testing.T, markdown string, opts Options, w, h int) (Model, *timing.Engine) {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(markdown))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	e := timing.New(d, cfg, clk)
	opts.Clock = clk
	m, _ := send(t, New(d, e, opts), tea.WindowSizeMsg{Width: w, Height: h})
	return m, e
}

func click(t *testing.T, m Model, x, y int) Model {
	t.Helper()
	m, _ = send(t, m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	return m
}

func wheel(t *testing.T, m Model, x, y int, b tea.MouseButton) Model {
	t.Helper()
	m, _ = send(t, m, tea.MouseWheelMsg{X: x, Y: y, Button: b})
	return m
}

// rowOf is the screen row whose tree column shows text.
func rowOf(t *testing.T, m Model, text string) int {
	t.Helper()
	for y, l := range strings.Split(m.Render(), "\n") {
		if i := strings.Index(l, "|"); i >= 0 && strings.Contains(l[:i], text) {
			return y
		}
	}
	t.Fatalf("no tree row %q in\n%s", text, m.Render())
	return 0
}

func manyHeadings(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "# Part %02d\n\nword%02d another%02d.\n\n", i, i, i)
	}
	return b.String()
}

func TestMouseTreeClickJumps(t *testing.T) {
	for _, w := range []int{60, 80, 120} {
		for _, title := range []string{"", "notes.md"} {
			t.Run(fmt.Sprintf("w%d/%q", w, title), func(t *testing.T) {
				m, e := mouseModel(t, mdDoc, Options{Title: title}, w, 12)
				m = tkey(t, m, "t")
				for _, it := range m.treeItems {
					m, _ = send(t, m, space) // playing, so the jump must also pause
					m = click(t, m, 2, rowOf(t, m, it.Text))
					if e.Pos() != it.Value || m.Playing() {
						t.Errorf("click on %q: pos %d playing %v, want %d paused", it.Text, e.Pos(), m.Playing(), it.Value)
					}
				}
			})
		}
	}
}

func TestMouseTreeClickMisses(t *testing.T) {
	m, e := mouseModel(t, mdDoc, Options{ClickPlay: true}, 80, 12)
	m = tkey(t, m, "t")
	e.Seek(3)
	var cols, rows int
	for _, p := range m.place(true) {
		if p.Slot == layout.SlotTree {
			cols, rows = p.Rect.W, p.Rect.H
		}
	}
	if cols == 0 {
		t.Fatal("no tree placed")
	}
	for name, at := range map[string][2]int{
		"title row":     {2, 0},
		"below items":   {2, rows - 1},
		"the bar":       {cols - 1, 1},
		"status":        {2, 11},
		"off the right": {200, 1},
		"negative":      {-1, -1},
	} {
		m2 := click(t, m, at[0], at[1])
		if e.Pos() != 3 || m2.Playing() {
			t.Errorf("%s: pos %d playing %v", name, e.Pos(), m2.Playing())
		}
	}
}

func TestMouseTreeClickScrolled(t *testing.T) {
	m, e := mouseModel(t, manyHeadings(30), Options{}, 80, 12)
	m = tkey(t, m, "t")
	for range 25 {
		m = tkey(t, m, "j")
	}
	m = click(t, m, 4, rowOf(t, m, "Part 20"))
	if want := m.treeItems[20].Value; e.Pos() != want {
		t.Errorf("pos = %d, want %d", e.Pos(), want)
	}
}

func TestMouseTreeClickParagraphFallback(t *testing.T) {
	m, e, _ := newTest(t, "alpha beta gamma.\n\ndelta epsilon.\n\nzeta eta.\n")
	m = tsize(t, m, 80, 12)
	m = tkey(t, m, "t")
	m = click(t, m, 3, rowOf(t, m, "delta"))
	if e.Pos() != 3 {
		t.Errorf("pos = %d, want 3", e.Pos())
	}
}

func TestMouseTreeClickKeepsFocusInReader(t *testing.T) {
	m, e := mouseModel(t, mdDoc, Options{}, 80, 12)
	m = tkey(t, m, "t")
	m = tkey(t, m, "t")
	if !m.treeOpen || m.treeFocus {
		t.Fatal("setup: tree should be open without the keys")
	}
	m = click(t, m, 2, rowOf(t, m, "Two"))
	if e.Pos() != m.treeItems[1].Value || m.treeFocus {
		t.Errorf("pos %d focus %v", e.Pos(), m.treeFocus)
	}
}

func TestMouseTreeClosedOrNarrowIsReaderClick(t *testing.T) {
	for name, tc := range map[string]struct {
		w    int
		open bool
	}{"closed": {80, false}, "narrow": {40, true}} {
		m, e := mouseModel(t, mdDoc, Options{ClickPlay: true}, tc.w, 12)
		if tc.open {
			m = tkey(t, m, "t")
		}
		m = click(t, m, 2, 3)
		if !m.Playing() || e.Pos() != 0 {
			t.Errorf("%s: playing %v pos %d", name, m.Playing(), e.Pos())
		}
	}
}

func TestMouseReaderClick(t *testing.T) {
	for _, tc := range []struct {
		name   string
		opts   Options
		button tea.MouseButton
		want   []bool // playing after each click
	}{
		{"off", Options{}, tea.MouseLeft, []bool{false, false}},
		{"on toggles", Options{ClickPlay: true}, tea.MouseLeft, []bool{true, false}},
		{"right ignored", Options{ClickPlay: true}, tea.MouseRight, []bool{false, false}},
		{"middle ignored", Options{ClickPlay: true}, tea.MouseMiddle, []bool{false, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := mouseModel(t, mdDoc, tc.opts, 80, 12)
			for i, want := range tc.want {
				m, _ = send(t, m, tea.MouseClickMsg{X: 40, Y: 5, Button: tc.button})
				if m.Playing() != want {
					t.Errorf("click %d: playing = %v, want %v", i+1, m.Playing(), want)
				}
			}
		})
	}
}

func TestMouseReaderClickOutsideReaderIgnored(t *testing.T) {
	m, _ := mouseModel(t, mdDoc, Options{ClickPlay: true, Title: "notes.md"}, 80, 12)
	for name, at := range map[string][2]int{"title": {5, 0}, "section": {5, 10}, "progress": {5, 11}} {
		if click(t, m, at[0], at[1]).Playing() {
			t.Errorf("%s click started play", name)
		}
	}
}

func TestMouseIgnoredUnderOverlays(t *testing.T) {
	for name, open := range map[string]func(*testing.T, Model) Model{
		"help":   func(t *testing.T, m Model) Model { return tkey(t, m, "?") },
		"search": func(t *testing.T, m Model) Model { return tkey(t, m, "/") },
		"marks":  func(t *testing.T, m Model) Model { return tkey(t, m, "m") },
	} {
		t.Run(name, func(t *testing.T) {
			m, e := mouseModel(t, mdDoc, Options{ClickPlay: true}, 80, 12)
			m = tkey(t, m, "t")
			m = tkey(t, m, "t")
			m = open(t, m)
			for _, at := range [][2]int{{2, 1}, {2, 2}, {2, 3}, {50, 5}} {
				m = click(t, m, at[0], at[1])
				m = wheel(t, m, at[0], at[1], tea.MouseWheelDown)
			}
			if m.Playing() || e.Pos() != 0 {
				t.Errorf("playing %v pos %d", m.Playing(), e.Pos())
			}
		})
	}
}

func TestMouseWheelStepsWords(t *testing.T) {
	m, e := mouseModel(t, "one two three four.\n", Options{}, 80, 12)
	last := m.doc.WordCount() - 1
	for i, tc := range []struct {
		b    tea.MouseButton
		want int
	}{
		{tea.MouseWheelUp, 0}, {tea.MouseWheelDown, 1}, {tea.MouseWheelDown, 2},
		{tea.MouseWheelUp, 1}, {tea.MouseWheelDown, 2}, {tea.MouseWheelDown, last}, {tea.MouseWheelDown, last},
		{tea.MouseWheelLeft, last}, {tea.MouseWheelRight, last},
	} {
		m = wheel(t, m, 40, 5, tc.b)
		if e.Pos() != tc.want {
			t.Fatalf("step %d: pos = %d, want %d", i, e.Pos(), tc.want)
		}
	}
}

func TestMouseWheelWhilePlayingKeepsPlaying(t *testing.T) {
	m, e := mouseModel(t, "one two three four.\n", Options{}, 80, 12)
	m, _ = send(t, m, space)
	m = wheel(t, m, 40, 5, tea.MouseWheelDown)
	if !m.Playing() || e.Pos() != 1 {
		t.Errorf("playing %v pos %d", m.Playing(), e.Pos())
	}
}

func TestMouseWheelOverTreeMovesSelection(t *testing.T) {
	m, e := mouseModel(t, manyHeadings(30), Options{}, 80, 12)
	m = tkey(t, m, "t")
	m = wheel(t, m, 2, 3, tea.MouseWheelDown)
	m = wheel(t, m, 2, 3, tea.MouseWheelDown)
	if m.tree.sel != 2 {
		t.Errorf("selection = %d, want 2", m.tree.sel)
	}
	m = wheel(t, m, 2, 3, tea.MouseWheelUp)
	if m.tree.sel != 1 || e.Pos() != 0 {
		t.Errorf("selection %d pos %d", m.tree.sel, e.Pos())
	}
	for range 40 {
		m = wheel(t, m, 2, 3, tea.MouseWheelDown)
	}
	if m.tree.sel != 29 {
		t.Errorf("selection = %d, want the last", m.tree.sel)
	}
}

func TestMouseWheelOnOtherPanesIgnored(t *testing.T) {
	m, e := mouseModel(t, mdDoc, Options{Title: "notes.md"}, 80, 12)
	for _, y := range []int{0, 10, 11} {
		m = wheel(t, m, 5, y, tea.MouseWheelDown)
	}
	if e.Pos() != 0 {
		t.Errorf("pos = %d", e.Pos())
	}
}

func TestMouseViewAsksForReports(t *testing.T) {
	for _, on := range []bool{false, true} {
		m, _ := mouseModel(t, mdDoc, Options{Mouse: on}, 80, 12)
		if got := m.View().MouseMode == tea.MouseModeCellMotion; got != on {
			t.Errorf("Mouse %v: cell motion = %v", on, got)
		}
	}
}
