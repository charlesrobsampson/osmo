package render

import (
	"strings"
	"testing"
	"time"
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

func TestLinesKeepTheWidthWithZeroWidthAndJoinedRunes(t *testing.T) {
	words := map[string]string{
		"hangul filler after syllable": "가ᅠ",
		"hangul jamo sequence":         "각",
		"leading filler":               "ᅠ가",
		"choseong filler":              "ᅟ가",
		"halfwidth filler":             "aㅤb",
		"zero width joiner":            "a‍b",
		"zero width non-joiner":        "a‌b",
		"zero width space":             "a​b",
		"variation selector":           "a️b",
		"combining marks":              "é̂x",
		"emoji sequence":               "👨‍👩‍👧",
		"only zero width":              "​‍",
		"filler alone":                 "ᅠ",
	}
	st := Style{Pivot: "7"}
	for name, w := range words {
		for width := 1; width <= 8; width++ {
			line := Pivot(w, width, st)
			if got := cond.StringWidth(strip(line)); got != width {
				t.Errorf("%s pivot @%d: %d cells", name, width, got)
			}
			if strings.Contains(line, "\x1b[7m") {
				if got := pivotColumn(t, line); got != PivotColumn(width) {
					t.Errorf("%s pivot @%d: pivot at cell %d, want %d", name, width, got, PivotColumn(width))
				}
			}
			if got := cond.StringWidth(Center(w, width, Style{})); got != width {
				t.Errorf("%s center @%d: %d cells", name, width, got)
			}
			if got := cond.StringWidth(strip(Ticker([]string{"x"}, w, []string{"y"}, width, st))); got != width {
				t.Errorf("%s ticker @%d: %d cells", name, width, got)
			}
			if got := cond.StringWidth(strip(Token([]string{w, "z"}, 0, width, st))); got != width {
				t.Errorf("%s token @%d: %d cells", name, width, got)
			}
			if got := cond.StringWidth(strip(Window(w, 1, width, st))); got != width {
				t.Errorf("%s window @%d: %d cells", name, width, got)
			}
		}
	}
}

func TestCutsNeverSplitAJoinedCluster(t *testing.T) {
	for name, w := range map[string]string{
		"hangul syllable and filler": "가\u1160가\u1160가",
		"emoji joined sequence":      "👨\u200d👩\u200d👧👨\u200d👩\u200d👧",
		"skin tones":                 "👍🏽👍🏽👍🏽",
	} {
		for width := 3; width <= 12; width++ {
			for _, line := range []string{clipStart(w, width), clipEnd(w, width)} {
				if got := cond.StringWidth(line); got > width {
					t.Errorf("%s @%d: %q is %d cells", name, width, line, got)
				}
			}
		}
	}
}

func TestLongCJKWordStaysFast(t *testing.T) {
	word := strings.Repeat("字", 20000)
	start := time.Now()
	Window(word, 5, 80, Style{Pivot: "7"})
	if d := time.Since(start); d > time.Second {
		t.Errorf("Window of a 20000-rune word took %v", d)
	}
}
