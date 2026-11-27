package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/render"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

var wideHeadings = []string{
	"Introduction", "Why a reader shows one word at a time", "Setting up the reader on a small terminal",
	"Speed and pauses", "Code blocks and tables without losing the thread", "Marks and jumps",
	"Saving your place", "Appendix",
}

func wideText() string {
	var b strings.Builder
	for i, h := range wideHeadings {
		fmt.Fprintf(&b, "# %s\n\nfirst words of part %d go here. and then a second sentence follows it.\n\n", h, i+1)
	}
	return b.String()
}

// wideModel is a cockpit reader on a w by h screen with the tree open and
// the panes moved by the commands.
func wideModel(t *testing.T, w, h int, color bool, moves ...string) Model {
	t.Helper()
	d, err := doc.ParseMarkdown(strings.NewReader(wideText()))
	if err != nil {
		t.Fatal(err)
	}
	clk := timing.NewFakeClock()
	cfg := timing.DefaultConfig()
	cfg.WPM = 60
	m := New(d, timing.New(d, cfg, clk), Options{Clock: clk, Color: color})
	m = resize(t, m, w, h)
	m = toPreset(t, m, "cockpit")
	for _, line := range moves {
		m, _ = command(t, m, line)
	}
	return m
}

var wideScenarios = []struct {
	name  string
	moves []string
}{
	{"shared row", nil},
	{"tree row", []string{"move tree row top"}},
	{"stats row", []string{"move stats row bottom"}},
}

func TestWidePanesNeverExceedTheScreen(t *testing.T) {
	for _, sc := range wideScenarios {
		for _, w := range []int{20, 40, 80, 160} {
			for _, h := range []int{6, 9, 12, 26} {
				for _, color := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s %dx%d color=%v", sc.name, w, h, color), func(t *testing.T) {
						lines := strings.Split(wideModel(t, w, h, color, sc.moves...).Render(), "\n")
						if len(lines) != h {
							t.Fatalf("%d rows drawn, want %d", len(lines), h)
						}
						for i, line := range lines {
							if got := lipgloss.Width(line); got > w {
								t.Errorf("row %d is %d wide: %q", i, got, line)
							}
						}
					})
				}
			}
		}
	}
}

func TestWideTreeShowsWholeHeadings(t *testing.T) {
	longest := 0
	for _, h := range wideHeadings {
		longest = max(longest, len(h))
	}
	tests := []struct {
		name         string
		w, h         int
		moves        []string
		wantAll      bool
		wantTreeCols int // the tree's column when it shares a row; 0 for any
	}{
		{"own row at 160", 160, 26, []string{"move tree row top"}, true, 0},
		{"own row at 80", 80, 26, []string{"move tree row top"}, true, 0},
		{"shared at 160 follows the headings", 160, 26, nil, true, 0},
		{"shared at 80 keeps its third", 80, 26, nil, false, 26},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := wideModel(t, tc.w, tc.h, false, tc.moves...)
			if tc.wantTreeCols > 0 && m.slotCols() != tc.wantTreeCols {
				t.Errorf("tree column is %d wide, want %d", m.slotCols(), tc.wantTreeCols)
			}
			if !tc.wantAll {
				return
			}
			screen := m.Render()
			for _, h := range wideHeadings {
				if !strings.Contains(screen, h) {
					t.Errorf("heading %q is cut\n%s", h, screen)
				}
			}
		})
	}
}

func TestShortWideTreeRowFollowsTheSelection(t *testing.T) {
	m := wideModel(t, 160, 9, false, "move tree row top")
	if h := rectOf(m, layout.SlotTree).H; h < 2 || h > 4 {
		t.Fatalf("tree row is %d high, the test wants a short one", h)
	}
	m = tkey(t, m, "t")
	for i, want := range wideHeadings {
		if i > 0 {
			m = tkey(t, m, "j")
		}
		var selected string
		for _, line := range strings.Split(m.Render(), "\n") {
			if strings.Contains(line, ">") && strings.Contains(line, want) {
				selected = line
			}
		}
		if selected == "" {
			t.Fatalf("after %d moves %q is not on screen\n%s", i, want, m.Render())
		}
	}
}

func TestStatsGridShowsTheWholeBreakdownInAShortRow(t *testing.T) {
	facts := []string{"word  ", "read  ", "speed ", "left  ", "part  ", "words ", "time  ", wideHeadings[0]}
	tests := []struct{ width, rows int }{{160, 3}, {160, 4}, {160, 6}, {160, 20}, {80, 3}, {80, 4}, {80, 6}}
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%dx%d", tc.width, tc.rows), func(t *testing.T) {
			m := wideModel(t, tc.width, 26, false)
			m, _ = typeKeys(t, m, "l")
			rows := m.statsSlot(tc.width, tc.rows)
			if len(rows) != tc.rows {
				t.Fatalf("%d rows drawn, want %d", len(rows), tc.rows)
			}
			screen := strings.Join(rows, "\n")
			for _, f := range facts {
				if !strings.Contains(screen, f) {
					t.Errorf("%q missing\n%s", f, screen)
				}
			}
			if !strings.Contains(screen, "--") {
				t.Errorf("no bar drawn\n%s", screen)
			}
			for _, r := range rows {
				if cellWidth(r) != tc.width {
					t.Errorf("row %q is %d wide, want %d", r, cellWidth(r), tc.width)
				}
			}
		})
	}
}

func TestStatsKeepsTheColumnFormWhenNarrow(t *testing.T) {
	m := wideModel(t, 100, 26, false)
	rows := m.statsSlot(28, 12)
	if !strings.HasPrefix(rows[0], "|word  1 / ") || !strings.HasPrefix(rows[1], "|read  ") || !strings.HasPrefix(rows[2], "|speed") {
		t.Errorf("one fact per line expected\n%s", strings.Join(rows, "\n"))
	}
}

func TestStatsGridWithoutHeadingsHasOnlyTheReadingFacts(t *testing.T) {
	m, _, _ := newTest(t, "one two three four five six seven eight")
	m = resize(t, m, 160, 26)
	screen := strings.Join(m.statsSlot(160, 3), "\n")
	if !strings.Contains(screen, "left  ") || strings.Contains(screen, "part  ") {
		t.Errorf("reading facts only expected\n%s", screen)
	}
}

func TestReaderUsesTheWholeWideRow(t *testing.T) {
	m := wideModel(t, 160, 26, false, "move tree row top", "move stats row bottom")
	if r := rectOf(m, layout.SlotReader); r.W != 160 {
		t.Fatalf("reader is %d wide, want 160", r.W)
	}
	m = seek(t, m, "second")
	for mode := modePivot; mode < modes; mode++ {
		lines := screenLines(m)
		widest := 0
		for _, l := range lines {
			widest = max(widest, cellWidth(l))
		}
		if mode == modePage && widest < 100 {
			t.Errorf("page wraps at %d cells in a 160 cell row", widest)
		}
		if mode == modeTicker {
			row := lines[wordRow(rectOf(m, layout.SlotReader).H)+rectOf(m, layout.SlotReader).Y]
			if i := strings.Index(row, "second"); i < 0 || cond.StringWidth(row[:i]) < render.PivotColumn(160)-6 {
				t.Errorf("ticker pivot is not at the middle of 160 cells: %q", row)
			}
		}
		m, _ = send(t, m, tea.KeyPressMsg{Code: 'r', Text: "r"})
	}
}

func TestWidePanesGolden(t *testing.T) {
	var b strings.Builder
	for _, sc := range wideScenarios {
		for _, w := range []int{20, 40, 80, 160} {
			for _, h := range []int{9, 12, 26} {
				for _, color := range []bool{false, true} {
					m := wideModel(t, w, h, color, sc.moves...)
					m, _ = typeKeys(t, m, "l")
					fmt.Fprintf(&b, "%s %dx%d color=%v\n%s\n", sc.name, w, h, color, m.Render())
				}
			}
		}
	}
	golden(t, "testdata/wide_panes.golden", b.String())
}

func TestWideStatsPaneGolden(t *testing.T) {
	var b strings.Builder
	for _, w := range []int{20, 40, 80, 160} {
		for _, rows := range []int{3, 6, 20} {
			for _, color := range []bool{false, true} {
				m := wideModel(t, w, 26, color)
				m, _ = typeKeys(t, m, "l")
				fmt.Fprintf(&b, "stats %dx%d color=%v\n%s\n", w, rows, color, strings.Join(m.statsSlot(w, rows), "\n"))
			}
		}
	}
	golden(t, "testdata/wide_stats.golden", b.String())
}
