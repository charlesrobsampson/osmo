package render

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs; run with -update to accept.\n--- got\n%s\n--- want\n%s", path, got, want)
	}
}

var tickerCases = []struct {
	name   string
	before []string
	cur    string
	after  []string
}{
	{"middle", []string{"the", "quick"}, "brown", []string{"fox", "jumps", "over"}},
	{"first word", nil, "Once", []string{"upon", "a", "time"}},
	{"last word", []string{"happily", "ever"}, "after.", nil},
	{"only word", nil, "alone", nil},
	{"long word", []string{"a"}, "internationalization", []string{"b"}},
	{"wide", []string{"日本"}, "語の世界", []string{"です"}},
	{"empty", nil, "", nil},
}

func TestTickerGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range tickerCases {
		for _, width := range []int{40, 21, 12} {
			fmt.Fprintf(&b, "%s @%d plain\n|%s|\n", c.name, width, Ticker(c.before, c.cur, c.after, width, Style{}))
			colored := Ticker(c.before, c.cur, c.after, width, Style{Word: "1", Pivot: "7", Context: "2"})
			fmt.Fprintf(&b, "%s @%d color\n|%s|\n", c.name, width, strings.ReplaceAll(colored, "\x1b", "ESC"))
		}
	}
	golden(t, "testdata/ticker.golden", b.String())
}

func TestTickerShape(t *testing.T) {
	st := Style{Word: "1", Pivot: "7", Context: "2"}
	for _, c := range tickerCases {
		for width := 0; width <= 60; width++ {
			for _, style := range []Style{{}, st} {
				line := Ticker(c.before, c.cur, c.after, width, style)
				if got := cond.StringWidth(strip(line)); got != max(width, 0) {
					t.Fatalf("%s @%d: %d cells: %q", c.name, width, got, strip(line))
				}
			}
		}
	}
}

func TestTickerKeepsThePivotOnItsColumn(t *testing.T) {
	st := Style{Pivot: "7"}
	for _, c := range tickerCases {
		if c.cur == "" {
			continue
		}
		for _, width := range []int{5, 11, 21, 40, 41} {
			line := Ticker(c.before, c.cur, c.after, width, st)
			if got, want := pivotColumn(t, line), PivotColumn(width); got != want {
				t.Errorf("%s @%d: pivot at %d, want %d: %q", c.name, width, got, want, strip(line))
			}
		}
	}
}

func TestTickerPlainMarksTheWord(t *testing.T) {
	got := Ticker([]string{"the"}, "brown", []string{"fox"}, 40, Style{})
	if !strings.Contains(got, "the[brown]fox") {
		t.Errorf("no marker in %q", got)
	}
	if strings.Contains(got, "\x1b") {
		t.Errorf("escape codes in plain line %q", got)
	}
	edge := Ticker(nil, "Once", []string{"upon"}, 40, Style{})
	if !strings.Contains(edge, "[Once]upon") {
		t.Errorf("start of document: %q", edge)
	}
}

var scrollCases = []struct {
	name   string
	before []string
	cur    string
	after  []string
}{
	{"middle", []string{"the", "quick", "brown"}, "fox", []string{"jumps", "over", "lazy"}},
	{"first word", nil, "Once", []string{"upon", "a", "time"}},
	{"last word", []string{"happily", "ever"}, "after.", nil},
	{"only word", nil, "alone", nil},
	{"long word", []string{"a"}, "internationalization", []string{"b"}},
	{"wide", []string{"日本"}, "語の世界", []string{"です"}},
	{"empty", nil, "", nil},
}

func TestScrollGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range scrollCases {
		for _, rows := range []int{1, 2, 3, 5, 7, 12} {
			for _, st := range []Style{{}, {Word: "1", Pivot: "7", Context: "2"}} {
				fmt.Fprintf(&b, "%s rows=%d plain=%v\n", c.name, rows, st == Style{})
				for _, l := range Scroll(c.before, c.cur, c.after, (rows-1)/2, rows, 21, st) {
					fmt.Fprintf(&b, "|%s|\n", strings.ReplaceAll(l, "\x1b", "ESC"))
				}
			}
		}
	}
	golden(t, "testdata/scroll.golden", b.String())
}

func TestScrollShape(t *testing.T) {
	st := Style{Word: "1", Pivot: "7", Context: "2"}
	for _, c := range scrollCases {
		for width := 0; width <= 60; width++ {
			for rows := 0; rows <= 30; rows++ {
				for _, style := range []Style{{}, st} {
					out := Scroll(c.before, c.cur, c.after, max(rows-1, 0)/2, rows, width, style)
					if len(out) != rows {
						t.Fatalf("%s rows %d: got %d lines", c.name, rows, len(out))
					}
					for _, l := range out {
						if got := cond.StringWidth(strip(l)); got != width {
							t.Fatalf("%s @%d: line of %d cells: %q", c.name, width, got, strip(l))
						}
					}
				}
			}
		}
	}
}

func TestScrollPutsEveryPivotOnTheColumn(t *testing.T) {
	words := []string{"the", "日本語", "brown", "世界の人", "jumps", "over", "lazy"}
	for _, width := range []int{20, 21, 40} {
		col := PivotColumn(width)
		out := Scroll(words[:3], words[3], words[4:], 3, 7, width, Style{Pivot: "7", Context: "2"})
		for i, l := range out {
			_, pv, _ := Split(words[i])
			line := strip(l)
			if at := cond.StringWidth(line[:strings.Index(line, pv)]); at != col {
				t.Errorf("@%d row %d: %q starts at cell %d, want %d in %q", width, i, pv, at, col, line)
			}
		}
	}
}

func TestScrollDimsOnlyTheContext(t *testing.T) {
	st := Style{Pivot: "7", Context: "2"}
	out := Scroll([]string{"a"}, "word", []string{"b"}, 1, 3, 20, st)
	if strings.Contains(out[1], "\x1b[2m") || !strings.Contains(out[1], "\x1b[7m") {
		t.Errorf("focus row %q", out[1])
	}
	for _, i := range []int{0, 2} {
		if !strings.Contains(out[i], "\x1b[2m") || strings.Contains(out[i], "\x1b[7m") {
			t.Errorf("context row %q", out[i])
		}
	}
}

func TestScrollPlainMarksOnlyTheFocusWord(t *testing.T) {
	out := Scroll([]string{"the"}, "brown", []string{"fox"}, 1, 3, 21, Style{})
	if strings.Count(strings.Join(out, ""), "[") != 1 || !strings.Contains(out[1], "[brown]") {
		t.Errorf("markers: %q", out)
	}
	if strings.Contains(strings.Join(out, ""), "\x1b") {
		t.Errorf("escape codes in plain scroll %q", out)
	}
}

func TestScrollDropsWhatDoesNotFit(t *testing.T) {
	before, after := []string{"a", "b", "c"}, []string{"d", "e", "f"}
	for _, c := range []struct {
		row, rows int
		want      string
	}{
		{0, 1, "x"},
		{0, 2, "x d"},
		{1, 3, "c x d"},
		{1, 5, "c x d e f"},
	} {
		var got []string
		for _, l := range Scroll(before, "x", after, c.row, c.rows, 9, Style{}) {
			if f := strings.Trim(l, " []"); f != "" {
				got = append(got, f)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("row %d of %d: %v, want %q", c.row, c.rows, got, c.want)
		}
	}
}
