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

var scrollLines = []Line{
	{Words: []string{"First", "paragraph", "ends"}, Cur: -1},
	{Cur: -1},
	{Words: []string{"Second", "starts", "here"}, Cur: 1},
	{Words: []string{"and", "runs", "on."}, Cur: -1},
}

func TestScrollGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range []struct {
		name  string
		lines []Line
		row   int
		rows  int
	}{
		{"middle", scrollLines, 2, 5},
		{"first line on top", scrollLines[2:], 0, 3},
		{"document start", scrollLines[2:], 2, 5},
		{"too few rows", scrollLines, 0, 1},
	} {
		for _, st := range []Style{{}, {Pivot: "7"}} {
			fmt.Fprintf(&b, "%s plain=%v\n", c.name, st == Style{})
			for _, l := range Scroll(c.lines, c.row, c.rows, 20, st) {
				fmt.Fprintf(&b, "|%s|\n", strings.ReplaceAll(l, "\x1b", "ESC"))
			}
		}
	}
	golden(t, "testdata/scroll.golden", b.String())
}

func TestScrollShape(t *testing.T) {
	for width := 0; width <= 30; width++ {
		for rows := 0; rows <= 6; rows++ {
			for _, st := range []Style{{}, {Pivot: "7"}} {
				out := Scroll(scrollLines, rows/2, rows, width, st)
				if len(out) != rows {
					t.Fatalf("rows %d: got %d lines", rows, len(out))
				}
				for _, l := range out {
					if got := cond.StringWidth(strip(l)); got != width {
						t.Fatalf("@%d: line of %d cells: %q", width, got, strip(l))
					}
				}
			}
		}
	}
}

func TestScrollWithoutACurrentLine(t *testing.T) {
	for _, l := range Scroll([]Line{{Words: []string{"x"}, Cur: -1}}, 1, 3, 10, Style{}) {
		if strings.TrimSpace(l) != "" {
			t.Errorf("drew %q without a current line", l)
		}
	}
}
