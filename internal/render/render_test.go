package render

import (
	"regexp"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func strip(s string) string { return sgr.ReplaceAllString(s, "") }

func TestPivotIndexTable(t *testing.T) {
	want := map[int]int{
		1: 0, 2: 1, 3: 1, 4: 1, 5: 1, 6: 2, 7: 2, 8: 2, 9: 2,
		10: 3, 11: 3, 12: 3, 13: 3, 14: 4, 15: 4, 16: 4, 17: 4, 18: 4, 19: 4, 20: 4,
	}
	for n := 1; n <= 20; n++ {
		if got := PivotIndex(strings.Repeat("a", n)); got != want[n] {
			t.Errorf("length %d: got %d, want %d", n, got, want[n])
		}
	}
}

func TestPivotIndexSpecial(t *testing.T) {
	cases := []struct {
		word string
		want int
	}{
		{"", 0},
		{"...", 1},                  // no letters: whole word is the core
		{`"hello"`, 2},              // core "hello" (5) -> offset 1, after the quote
		{"(a)", 1},                  // single letter
		{"world.", 1},               // trailing punctuation ignored
		{"—well", 2},                // leading dash
		{"日本語", 1},                  // wide characters count one each
		{"日本語の世界", 2},               // 6 characters
		{"école", 2},               // é (e plus a mark) is one letter; 5 letters give the second, c, at rune 2
		{"étude", 1},                // precomposed
		{"ａｂｃ", 1},                  // fullwidth
		{"don't", 1},                // apostrophe inside counts as part of core: 5 -> 1
		{"x́", 0},                   // single letter with mark
		{"́", 0},                    // lone mark
		{"internationalization", 4}, // 20 letters
	}
	for _, c := range cases {
		if got := PivotIndex(c.word); got != c.want {
			t.Errorf("%q: got %d, want %d", c.word, got, c.want)
		}
	}
}

// pivotColumn finds where the highlighted letter starts, in cells.
func pivotColumn(t interface {
	Helper()
	Fatalf(string, ...any)
}, line string) int {
	t.Helper()
	const open = "\x1b[7m"
	i := strings.Index(line, open)
	if i < 0 {
		t.Fatalf("no highlight in %q", line)
	}
	return cond.StringWidth(strip(line[:i]))
}

var testWords = []string{
	"a", "an", "the", "reading", "word", "extraordinarily", "internationalization",
	`"quoted,"`, "(paren)", "—dash", "日本語", "日本語の世界", "ａｂｃｄ", "école",
	"https://example.com/a/very/long/path", "x", "...",
}

func TestAlignment(t *testing.T) {
	st := Style{Pivot: "7"}
	for _, width := range []int{1, 2, 5, 11, 20, 40, 41} {
		col := PivotColumn(width)
		for _, w := range testWords {
			line := Pivot(w, width, st)
			if got := cond.StringWidth(strip(line)); got != width {
				t.Errorf("width %d %q: line is %d cells", width, w, got)
			}
			if !strings.Contains(line, "\x1b[7m") {
				continue // pivot letter clipped away at tiny widths
			}
			if got := pivotColumn(t, line); got != col {
				t.Errorf("width %d %q: pivot at %d, want %d", width, w, got, col)
			}
		}
	}
}

func TestPivotLetterIsHighlighted(t *testing.T) {
	line := Pivot("reading", 20, Style{Pivot: "1;31"})
	if !strings.Contains(line, "\x1b[1;31ma\x1b[0m") {
		t.Errorf("pivot letter not highlighted: %q", line)
	}
	if strip(line) != strings.Repeat(" ", 10-2)+"reading"+strings.Repeat(" ", 20-10-5) {
		t.Errorf("unexpected layout %q", strip(line))
	}
}

func TestWidePivot(t *testing.T) {
	line := Pivot("日本語", 10, Style{Pivot: "7"})
	if got := pivotColumn(t, line); got != 5 {
		t.Errorf("pivot at %d", got)
	}
	if !strings.Contains(line, "\x1b[7m本\x1b[0m") {
		t.Errorf("wrong pivot letter: %q", line)
	}
	if cond.StringWidth(strip(line)) != 10 {
		t.Errorf("width %d", cond.StringWidth(strip(line)))
	}
}

func TestClipKeepsPivot(t *testing.T) {
	long := strings.Repeat("a", 30) + "b" + strings.Repeat("c", 30)
	line := Pivot(long, 10, Style{Pivot: "7"})
	plain := strip(line)
	if cond.StringWidth(plain) != 10 {
		t.Fatalf("width: %q", plain)
	}
	if !strings.HasSuffix(plain, "…") {
		t.Errorf("end not marked: %q", plain)
	}
	if got := pivotColumn(t, line); got != 5 {
		t.Errorf("pivot moved to %d", got)
	}
	// a long word before the pivot gets a leading ellipsis (pivot of 30 a's is index 4)
	line = Pivot(strings.Repeat("x", 3)+"—"+strings.Repeat("y", 3)+strings.Repeat("z", 3), 4, Style{Pivot: "7"})
	if cond.StringWidth(strip(line)) != 4 {
		t.Errorf("small width: %q", strip(line))
	}
}

func TestPivotLines(t *testing.T) {
	st := Style{Pivot: "7"}
	top, mid, bottom := PivotLines("reading", 21, st)
	if mid != Pivot("reading", 21, st) {
		t.Error("middle line differs from Pivot")
	}
	for _, l := range []string{top, bottom} {
		if cond.StringWidth(l) != 21 || strings.Index(l, "|") != PivotColumn(21) {
			t.Errorf("bad guide %q", l)
		}
	}
}

func TestCenterSymmetry(t *testing.T) {
	for _, width := range []int{1, 4, 5, 20, 21} {
		for _, w := range testWords {
			line := Center(w, width, Style{})
			if cond.StringWidth(line) != width {
				t.Errorf("width %d %q: %d cells", width, w, cond.StringWidth(line))
			}
			trim := strings.TrimLeft(line, " ")
			left := cond.StringWidth(line) - cond.StringWidth(trim)
			trim2 := strings.TrimRight(line, " ")
			right := cond.StringWidth(line) - cond.StringWidth(trim2)
			if strings.TrimSpace(line) == "" {
				continue
			}
			if d := right - left; d < 0 || d > 1 {
				t.Errorf("width %d %q: left %d right %d", width, w, left, right)
			}
		}
	}
	if got := Center("ab", 6, Style{}); got != "  ab  " {
		t.Errorf("got %q", got)
	}
	if got := Center("ab", 7, Style{}); got != "  ab   " {
		t.Errorf("odd: got %q", got)
	}
	if got := Center("日本", 8, Style{}); got != "  日本  " {
		t.Errorf("wide: got %q", got)
	}
	if got := Center("abcdefgh", 5, Style{}); cond.StringWidth(got) != 5 || !strings.Contains(got, "…") {
		t.Errorf("clip: got %q", got)
	}
}

func TestPlainPath(t *testing.T) {
	for _, w := range testWords {
		for _, width := range []int{1, 7, 30} {
			if strings.Contains(Pivot(w, width, Style{}), "\x1b") || strings.Contains(Center(w, width, Style{}), "\x1b") {
				t.Errorf("escape in plain output for %q", w)
			}
			st := Style{Word: "2", Pivot: "1;31", Guide: "90"}
			if strip(Pivot(w, width, st)) != Pivot(w, width, Style{}) {
				t.Errorf("styled text differs from plain for %q", w)
			}
			if strip(Center(w, width, st)) != Center(w, width, Style{}) {
				t.Errorf("styled center differs from plain for %q", w)
			}
		}
	}
}

func TestEmptyAndTiny(t *testing.T) {
	if Pivot("word", 0, Style{}) != "" || Center("word", -1, Style{}) != "" {
		t.Error("non-positive width should give an empty line")
	}
	if got := Pivot("", 6, Style{}); got != "      " {
		t.Errorf("empty word: %q", got)
	}
}

func TestPropertyWidthsAndAlignment(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		word := rapid.OneOf(
			rapid.StringMatching(`[^\s]{0,40}`),
			rapid.StringMatching("[a가\u1100\u115f\u1160\u11a8\u3164\u200b\u200c\u200d\ufe0f\u0301👨字\U0001F3FB🇸\u0e33\u094d\u0600\U000e0020\u0b4d\U0001F1FA]{0,12}"),
		).Draw(t, "word")
		width := rapid.IntRange(1, 60).Draw(t, "width")
		st := Style{Pivot: "7"}
		line := Pivot(word, width, st)
		if got := cond.StringWidth(strip(line)); got != width {
			t.Fatalf("pivot line %q is %d cells, want %d", strip(line), got, width)
		}
		for name, l := range map[string]string{
			"ticker": Ticker([]string{"x"}, word, []string{"y"}, width, st),
			"token":  Token([]string{word, "z"}, 0, width, st),
			"window": Window(word, 1, width, st),
		} {
			if got := cond.StringWidth(strip(l)); got != width {
				t.Fatalf("%s line for %q is %d cells, want %d", name, word, got, width)
			}
		}
		if got := cond.StringWidth(Center(word, width, Style{})); got != width {
			t.Fatalf("center line is %d cells, want %d", got, width)
		}
		if strings.Contains(line, "\x1b[7m") {
			if got := pivotColumn(t, line); got != PivotColumn(width) {
				t.Fatalf("%q width %d: pivot at %d", word, width, got)
			}
		}
		if i := PivotIndex(word); word != "" && (i < 0 || i >= len([]rune(word))) {
			t.Fatalf("%q: index %d out of range", word, i)
		}
	})
}

func TestWidePivotSmallWidths(t *testing.T) {
	for width := 1; width <= 4; width++ {
		line := Pivot("字字字", width, Style{Pivot: "7"})
		if got := cond.StringWidth(strip(line)); got != width {
			t.Errorf("width %d: %d cells", width, got)
		}
		if got := pivotColumn(t, line); got != PivotColumn(width) {
			t.Errorf("width %d: pivot at %d", width, got)
		}
	}
	if got := Pivot("字字字", 1, Style{}); got != "…" {
		t.Errorf("width 1: %q", got)
	}
}

func TestZeroWidthNeverPivot(t *testing.T) {
	for _, w := range []string{"a\tb\u200bc", "\u200bab", "ab\u200b"} {
		i := PivotIndex(w)
		if r := []rune(w)[i]; cond.RuneWidth(r) == 0 {
			t.Errorf("%q: pivot is a zero-width rune at %d", w, i)
		}
	}
}
