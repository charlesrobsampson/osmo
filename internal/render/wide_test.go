package render

import (
	"strings"
	"testing"
)

func TestWideWordsKeepThePivotColumnInEveryMode(t *testing.T) {
	st := Style{Pivot: "7", Context: "2"}
	words := []string{
		"日本語の文章です", "日本語の", "全角文字", "漢字", "a日b", "école", "日́本語",
		"ａｂｃｄ", "한국어", "ｱｲｳ", "wide", "x",
	}
	context := []string{"日本語の世界", "word", "テスト"}
	for _, width := range []int{20, 21, 40, 99, 100} {
		col := PivotColumn(width)
		for _, w := range words {
			modes := map[string]string{
				"pivot":  Pivot(w, width, st),
				"ticker": Ticker(context, w, context, width, st),
				"scroll": Scroll(context, w, context, 3, 7, width, st)[3],
			}
			for mode, line := range modes {
				if got := pivotColumn(t, line); got != col {
					t.Errorf("%s @%d %q: pivot at cell %d, want %d", mode, width, w, got, col)
				}
			}
		}
	}
}

func TestWordStartsAtTheSameColumnInPivotAndTicker(t *testing.T) {
	for _, w := range []string{"日本語の", "全角文字", "a日b", "école", "word"} {
		for _, width := range []int{20, 21, 100} {
			start := func(line string) int { return cond.StringWidth(line[:strings.Index(line, w)]) }
			p := Pivot(w, width, Style{})
			if got, want := start(Ticker([]string{"x"}, w, []string{"y"}, width, Style{})), start(p); got != want {
				t.Errorf("ticker @%d %q starts at %d, pivot at %d", width, w, got, want)
			}
			if got, want := start(Scroll(nil, w, nil, 0, 1, width, Style{})[0]), start(p); got != want {
				t.Errorf("scroll @%d %q starts at %d, pivot at %d", width, w, got, want)
			}
		}
	}
}
