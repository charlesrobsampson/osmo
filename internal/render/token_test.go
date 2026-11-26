package render

import (
	"fmt"
	"strings"
	"testing"
)

var tokenCases = []struct {
	name  string
	parts []string
}{
	{"path", []string{"path/", "to/", "file.", "txt"}},
	{"url", []string{"https://", "example.", "com/", "a/", "b"}},
	{"one part", []string{"internationalization"}},
	{"wide", []string{"日本語の", "世界です"}},
	{"punctuation around", []string{"(a/", "b/", "c)."}},
	{"empty", []string{""}},
}

func TestTokenGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range tokenCases {
		for cur := range c.parts {
			for _, width := range []int{40, 21, 12} {
				fmt.Fprintf(&b, "%s part %d @%d plain\n|%s|\n", c.name, cur, width, Token(c.parts, cur, width, Style{}))
				colored := Token(c.parts, cur, width, Style{Word: "1", Pivot: "7", Context: "2"})
				fmt.Fprintf(&b, "%s part %d @%d color\n|%s|\n", c.name, cur, width, strings.ReplaceAll(colored, "\x1b", "ESC"))
			}
		}
	}
	golden(t, "testdata/token.golden", b.String())
}

func TestTokenShapeAndPivotColumn(t *testing.T) {
	st := Style{Word: "1", Pivot: "7", Context: "2"}
	for _, c := range tokenCases {
		for cur, part := range c.parts {
			for width := 0; width <= 60; width++ {
				for _, style := range []Style{{}, st} {
					line := Token(c.parts, cur, width, style)
					if got := cond.StringWidth(strip(line)); got != max(width, 0) {
						t.Fatalf("%s part %d @%d: %d cells: %q", c.name, cur, width, got, strip(line))
					}
				}
				if part == "" || width < 5 {
					continue
				}
				line := Token(c.parts, cur, width, Style{Pivot: "7"})
				if got, want := pivotColumn(t, line), PivotColumn(width); got != want {
					t.Errorf("%s part %d @%d: pivot at %d, want %d: %q", c.name, cur, width, got, want, strip(line))
				}
			}
		}
	}
}

func TestTokenPivotIsPickedByThePartsOwnLength(t *testing.T) {
	// "to/" has two letters, so its pivot is the second, "o", whatever the token around it.
	line := Token([]string{"path/", "to/", "file.", "txt"}, 1, 40, Style{Pivot: "7"})
	if !strings.Contains(line, "\x1b[7mo\x1b[0m") {
		t.Errorf("pivot of to/ is not o: %q", line)
	}
}

func TestTokenPlainMarksThePart(t *testing.T) {
	parts := []string{"path/", "to/", "file.", "txt"}
	for cur, want := range []string{"[path/]to/file.txt", "path/[to/]file.txt", "path/to/[file.]txt", "path/to/file.[txt]"} {
		line := Token(parts, cur, 40, Style{})
		if !strings.Contains(line, want) || strings.Contains(line, "\x1b") {
			t.Errorf("part %d: %q does not hold %q", cur, line, want)
		}
	}
}

func TestTokenColorMarksThePartWithoutBrackets(t *testing.T) {
	line := Token([]string{"path/", "to/", "file.", "txt"}, 1, 40, Style{Word: "1", Pivot: "7", Context: "2"})
	if strings.Contains(strip(line), "[") || !strings.Contains(strip(line), "path/to/file.txt") {
		t.Errorf("colored line %q", strip(line))
	}
	if !strings.Contains(line, "\x1b[2mpath/\x1b[0m") {
		t.Errorf("the part before is not in the context color: %q", line)
	}
}

var windowWords = []string{
	"short", "https://example.com/a/very/long/path/to/some/file.txt", "日本語の世界日本語の世界日本語の世界日本語の世界",
	"((((((((((((((((((((word", "internationalization", "",
}

func TestWindowAtZeroIsThePivotView(t *testing.T) {
	for _, w := range windowWords {
		for _, width := range []int{12, 21, 40} {
			if got, want := Window(w, 0, width, Style{Pivot: "7"}), Pivot(w, width, Style{Pivot: "7"}); got != want {
				t.Errorf("%q @%d: %q, want %q", w, width, got, want)
			}
		}
	}
}

func TestWindowReachesBothEndsOfTheWord(t *testing.T) {
	for _, w := range windowWords {
		if w == "" {
			continue
		}
		for _, width := range []int{12, 21, 40} {
			lo, hi := ShiftRange(w, width)
			runes := []rune(w)
			if got := strip(Window(w, hi, width, Style{})); !strings.HasSuffix(strings.TrimRight(got, " "), string(runes[len(runes)-1:])) {
				t.Errorf("%q @%d shift %d does not reach the end: %q", w, width, hi, got)
			}
			if got := strip(Window(w, lo, width, Style{})); !strings.HasPrefix(strings.TrimLeft(got, " "), string(runes[:1])) {
				t.Errorf("%q @%d shift %d does not reach the start: %q", w, width, lo, got)
			}
		}
	}
}

func TestWindowStepsCoverTheWholeWord(t *testing.T) {
	// Moving by half a width at a time shows every character of the word at some step.
	for _, w := range windowWords {
		for _, width := range []int{12, 21, 40} {
			lo, hi := ShiftRange(w, width)
			seen := map[rune]bool{}
			for shift := lo; ; shift += width / 2 {
				shift = min(shift, hi)
				for _, r := range Window(w, shift, width, Style{}) {
					seen[r] = true
				}
				if shift == hi {
					break
				}
			}
			for _, r := range w {
				if !seen[r] {
					t.Errorf("%q @%d: %q never shown", w, width, r)
				}
			}
		}
	}
}

func TestWindowShape(t *testing.T) {
	st := Style{Word: "1", Pivot: "7", Context: "2"}
	for _, w := range windowWords {
		for width := 0; width <= 50; width++ {
			lo, hi := ShiftRange(w, width)
			for shift := lo - 3; shift <= hi+3; shift++ {
				for _, style := range []Style{{}, st} {
					line := Window(w, shift, width, style)
					if got := cond.StringWidth(strip(line)); got != max(width, 0) {
						t.Fatalf("%q @%d shift %d: %d cells: %q", w, width, shift, got, strip(line))
					}
				}
			}
		}
	}
}

func TestWindowShowsEllipsisWhereTextIsHidden(t *testing.T) {
	w := "https://example.com/a/very/long/path/to/some/file.txt"
	_, hi := ShiftRange(w, 21)
	got := strip(Window(w, 5, 21, Style{}))
	if !strings.HasPrefix(got, "…") && !strings.Contains(got, "…") {
		t.Errorf("a window in the middle shows no cut: %q", got)
	}
	if end := strip(Window(w, hi, 21, Style{})); strings.HasSuffix(end, "…") {
		t.Errorf("the end of the word is cut off: %q", end)
	}
}

func TestShiftRangeOfAWordThatFits(t *testing.T) {
	if lo, hi := ShiftRange("short", 40); lo != 0 || hi != 0 {
		t.Errorf("range = %d..%d, want 0..0", lo, hi)
	}
}
