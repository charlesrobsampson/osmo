package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/render"
)

func TestWideWordsKeepThePivotCellInEveryMode(t *testing.T) {
	m, _, _ := newTest(t, "wide 日本語の文章です 全角文字 テスト word 漢字 end")
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	// pivot mode draws the long first word in parts, so its shown text is the part
	for _, tc := range []struct{ word, shown string }{
		{"全角文字", "全角文字"}, {"日本語の文章です", "日本語の"}, {"wide", "wide"},
	} {
		m = seek(t, m, tc.word)
		for mode := modePivot; mode < modes; mode++ {
			row := screenLines(m)[wordRow(m.paneRows())]
			if mode != modePage {
				shown := tc.shown
				if mode != modePivot {
					shown = tc.word
				}
				i := strings.Index(row, shown)
				if i < 0 {
					t.Fatalf("mode %d %q: not on the word row %q", mode, tc.word, row)
				}
				before, _, _ := render.Split(shown)
				if got := cond.StringWidth(row[:i]) + cond.StringWidth(before); got != render.PivotColumn(100) {
					t.Errorf("mode %d %q: pivot letter at cell %d, want %d", mode, tc.word, got, render.PivotColumn(100))
				}
			}
			m, _ = send(t, m, press('r'))
		}
	}
}
