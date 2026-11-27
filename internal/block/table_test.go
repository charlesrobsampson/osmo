package block

import (
	"fmt"
	"strings"
	"testing"
)

func render(lines []Line) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.String()
	}
	return strings.Join(out, "\n")
}

func TestTableLines(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		view View
		want string
	}{
		{"plain grid", "| a | bb |\n|---|---|\n| 1 | 2 |", View{Width: 20, Height: 5},
			"a | bb\n--+---\n1 | 2 "},
		{"unicode borders", "| a | bb |\n|---|---|\n| 1 | 2 |", View{Width: 20, Height: 5, Unicode: true},
			"a │ bb\n──┼───\n1 │ 2 "},
		{"alignment markers", "| l | r | c | n |\n|:--|--:|:-:|---|\n| 1 | 2 | 3 | 4 |\n| long | long | long | long |", View{Width: 40, Height: 6},
			"l    |    r |  c   | n   \n-----+------+------+-----\n1    |    2 |  3   | 4   \nlong | long | long | long"},
		{"empty cells", "| a | b |\n|---|---|\n|   | x |\n| y |   |", View{Width: 20, Height: 6},
			"a | b\n--+--\n  | x\ny |  "},
		{"ragged rows", "| a | b |\n|---|---|\n| 1 |\n| 1 | 2 | 3 |", View{Width: 20, Height: 6},
			"a | b\n--+--\n1 |  \n1 | 2"},
		{"escaped bar", `| a\|b | c |` + "\n|---|---|\n| 1 | 2 |", View{Width: 20, Height: 5},
			"a|b | c\n----+--\n1   | 2"},
		{"header only", "| a | b |\n|---|---|", View{Width: 20, Height: 5},
			"a | b\n--+--"},
		{"wide characters pad by cells", "| 名前 | b |\n|---|---|\n| a | 日本語 |", View{Width: 20, Height: 5},
			"名前 | b     \n-----+-------\na    | 日本語"},
		{"long cell wraps", "| a |\n|---|\n| " + strings.Repeat("x", 30) + " |", View{Width: 40, Height: 6},
			"a" + strings.Repeat(" ", 23) + "\n" + strings.Repeat("-", 24) + "\n" + strings.Repeat("x", 24) + "\n" + "xxxxxx" + strings.Repeat(" ", 18)},
		{"wrap at spaces, other cells stay on the first line", "| a | b |\n|---|---|\n| one two three four five six seven | z |", View{Width: 40, Height: 8},
			"a                        | b\n-------------------------+--\none two three four five  | z\nsix seven                |  "},
		{"wide characters wrap without being split", "| a |\n|---|\n| " + strings.Repeat("日", 20) + " |", View{Width: 40, Height: 6, Unicode: true},
			"a" + strings.Repeat(" ", 23) + "\n" + strings.Repeat("─", 24) + "\n" + strings.Repeat("日", 12) + "\n" + strings.Repeat("日", 8) + strings.Repeat(" ", 8)},
		{"wide character in a column of odd width", "| 日日日 |\n|---|\n| 1 |", View{Width: 5, Height: 6},
			"日日 \n日   \n-----\n1    "},
		{"a header as tall as the view scrolls away, held at the last row", "| " + strings.Repeat("h", 60) + " |\n|---|\n| 1 |", View{Width: 20, Height: 4, Row: 9},
			strings.Repeat("h", 20) + "\n" + strings.Repeat("h", 20) + "\n" + strings.Repeat("-", 20) + "\n1" + strings.Repeat(" ", 19)},
		{"a header that leaves one row stays", "| " + strings.Repeat("h", 40) + " |\n|---|\n| 1 |", View{Width: 20, Height: 4},
			strings.Repeat("h", 20) + "\n" + strings.Repeat("h", 20) + "\n" + strings.Repeat("-", 20) + "\n1" + strings.Repeat(" ", 19)},
		{"spaces inside a cell that fits are kept", "| a |\n|---|\n| x  y |", View{Width: 20, Height: 4},
			"a   \n----\nx  y"},
		{"a long header wraps and stays", "| " + strings.Repeat("h", 30) + " |\n|---|\n| 1 |\n| 2 |\n| 3 |", View{Width: 40, Height: 5, Row: 1},
			strings.Repeat("h", 24) + "\nhhhhhh" + strings.Repeat(" ", 18) + "\n" + strings.Repeat("-", 24) + "\n2" + strings.Repeat(" ", 23) + "\n3" + strings.Repeat(" ", 23)},
		{"rows scroll a line at a time through a wrapped cell", "| a |\n|---|\n| " + strings.Repeat("x", 30) + " |\n| 2 |", View{Width: 40, Height: 4, Row: 1},
			"a" + strings.Repeat(" ", 23) + "\n" + strings.Repeat("-", 24) + "\nxxxxxx" + strings.Repeat(" ", 18) + "\n2" + strings.Repeat(" ", 23)},
		{"line cut at the window", "| aaaa | bbbb | cccc |\n|---|---|---|\n| 1 | 2 | 3 |", View{Width: 12, Height: 5},
			"aaaa | bbbb~\n-----+-----~\n1    | 2   ~"},
		{"scrolled a column", "| aaaa | bbbb | cccc |\n|---|---|---|\n| 1 | 2 | 3 |", View{Width: 12, Height: 5, Col: 1},
			"bbbb | cccc\n-----+-----\n2    | 3   "},
		{"scroll past the end is held", "| aaaa | bbbb | cccc |\n|---|---|---|\n| 1 | 2 | 3 |", View{Width: 12, Height: 5, Col: 9},
			"bbbb | cccc\n-----+-----\n2    | 3   "},
		{"header stays while rows scroll", "| h |\n|---|\n| 1 |\n| 2 |\n| 3 |\n| 4 |", View{Width: 10, Height: 4, Row: 2},
			"h\n-\n3\n4"},
		{"too short for the rows", "| h |\n|---|\n| 1 |\n| 2 |", View{Width: 10, Height: 3},
			"h\n-\n1"},
		{"one row high", "| h |\n|---|\n| 1 |", View{Width: 10, Height: 1}, "h"},
		{"too narrow for a column it wraps to the width", "| abcdef |\n|---|\n| 1 |", View{Width: 3, Height: 5},
			"abc\ndef\n---\n1  "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lines, _ := ParseTable(tc.raw).Lines(tc.view)
			if got := render(lines); got != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestTableMax(t *testing.T) {
	var raw strings.Builder
	raw.WriteString("| a | b | c |\n|---|---|---|\n")
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&raw, "| %d | xxxxxxxx | y |\n", i)
	}
	tests := []struct {
		name string
		view View
		want Max
	}{
		{"fits", View{Width: 40, Height: 30}, Max{0, 0}},
		{"tall", View{Width: 40, Height: 10}, Max{12, 0}},
		{"wide", View{Width: 10, Height: 30}, Max{0, 2}},
		{"two columns fit", View{Width: 14, Height: 30}, Max{0, 1}},
	}
	long := "| a |\n|---|\n| " + strings.Repeat("word ", 20) + " |\n| 2 |"
	if _, got := ParseTable(long).Lines(View{Width: 40, Height: 4}); got.Row != 3 {
		t.Errorf("a wrapped row counts all its lines: max row %d, want 3", got.Row)
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, got := ParseTable(raw.String()).Lines(tc.view); got != tc.want {
				t.Errorf("max %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseTableAlign(t *testing.T) {
	got := ParseTable("| a | b | c | d |\n|:--|--:|:-:|---|").Align
	want := []Align{AlignLeft, AlignRight, AlignCenter, AlignNone}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("column %d aligned %v, want %v", i, got[i], want[i])
		}
	}
}

func TestTableTallHeaderReachesEveryRow(t *testing.T) {
	raw := "| " + strings.Repeat("h", 60) + " |\n|---|\n| r1 |\n| r2 |\n| r3 |"
	view := View{Width: 20, Height: 4}
	_, limit := ParseTable(raw).Lines(view)
	seen := ""
	for row := 0; row <= limit.Row; row++ {
		view.Row = row
		lines, _ := ParseTable(raw).Lines(view)
		seen += render(lines)
	}
	for _, want := range []string{"r1", "r2", "r3", strings.Repeat("h", 20)} {
		if !strings.Contains(seen, want) {
			t.Errorf("%q never shown, max row %d", want, limit.Row)
		}
	}
}
