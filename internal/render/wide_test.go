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
	for _, width := range []int{3, 4, 20, 21, 40, 99, 100} {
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

// A word over the long-word limit is drawn in parts in pivot mode, so its text
// starts where the part's own pivot letter puts it, while ticker and scroll draw the
// whole word: the starts differ by design, the pivot letter never leaves the column.
func TestSplitWideWordKeepsThePivotColumnAndStartsApartByDesign(t *testing.T) {
	const word, width = "日本語の文章です", 100
	st := Style{Pivot: "7"}
	parts := []string{"日本語の", "文章です"}
	col := PivotColumn(width)
	for i := range parts {
		if got := pivotColumn(t, Token(parts, i, width, st)); got != col {
			t.Errorf("part %d: pivot at %d, want %d", i, got, col)
		}
	}
	start := func(line, text string) int { return cond.StringWidth(line[:strings.Index(line, text)]) }
	whole := start(Ticker(nil, word, nil, width, Style{}), word)
	if got := start(Scroll(nil, word, nil, 0, 1, width, Style{})[0], word); got != whole || whole != 46 {
		t.Errorf("whole word starts at %d (scroll %d), want 46", whole, got)
	}
	if got := start(Token(parts, 0, width, Style{}), "日本語の"); got != 48 {
		t.Errorf("first part starts at %d, want 48", got)
	}
}
