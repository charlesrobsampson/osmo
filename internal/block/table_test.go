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
		{"fits", View{Width: 40, Height: 30}, Max{Row: 0, Col: 0}},
		{"tall", View{Width: 40, Height: 10}, Max{Row: 12, Col: 0}},
		{"wide", View{Width: 10, Height: 30}, Max{Row: 0, Col: 2}},
		{"two columns fit by narrowing", View{Width: 14, Height: 30}, Max{Row: 12, Col: 0}},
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

func TestTableFitsTheWidth(t *testing.T) {
	long := strings.Repeat("word ", 9) + "TAIL"
	src := "| name | note | owner |\n|---|---|---|\n| a | " + long + " | sam |\n| bb | short | " + long + " |\n"
	for _, width := range []int{20, 25, 30, 40, 60, 80} {
		for _, unicode := range []bool{false, true} {
			t.Run(fmt.Sprintf("w=%d unicode=%v", width, unicode), func(t *testing.T) {
				lines, limit := ParseTable(src).Lines(View{Width: width, Height: 200, Unicode: unicode})
				got := render(lines)
				for _, l := range lines {
					if w := cond.StringWidth(l.String()); w > width {
						t.Fatalf("a line is %d cells wide, over %d:\n%s", w, width, got)
					}
				}
				if strings.Contains(got, "~") || strings.Contains(got, "…") {
					t.Errorf("a cell is cut:\n%s", got)
				}
				for _, c := range append(strings.Fields(long), "name", "note", "owner", "short") {
					if !strings.Contains(strings.ReplaceAll(got, "\n", ""), c) {
						t.Errorf("%q is not readable:\n%s", c, got)
					}
				}
				if width >= 40 && limit.Col != 0 {
					t.Errorf("at %d cells the columns fit and need no sideways scroll, max col %d", width, limit.Col)
				}
			})
		}
	}
}

func TestTableScrollsOnlyBelowMinimumColumns(t *testing.T) {
	var head, rule, row []string
	for i := 0; i < 10; i++ {
		head, rule, row = append(head, fmt.Sprintf("h%d", i)), append(rule, "---"), append(row, fmt.Sprintf("r%dxx", i))
	}
	src := "| " + strings.Join(head, " | ") + " |\n|" + strings.Join(rule, "|") + "|\n| " + strings.Join(row, " | ") + " |\n"
	lines, limit := ParseTable(src).Lines(View{Width: 20, Height: 20})
	if limit.Col == 0 {
		t.Fatalf("ten columns cannot fit 20 cells and must scroll sideways:\n%s", render(lines))
	}
	seen := ""
	for col := 0; col <= limit.Col; col++ {
		lines, _ := ParseTable(src).Lines(View{Width: 20, Height: 20, Col: col})
		seen += render(lines)
	}
	for i := 0; i < 10; i++ {
		if !strings.Contains(strings.ReplaceAll(seen, "\n", ""), fmt.Sprintf("r%dxx", i)) {
			t.Errorf("column %d is never readable:\n%s", i, seen)
		}
	}
}

func TestTableNoWrapCutsCells(t *testing.T) {
	raw := "| name | note |\n|---|---|\n| a | " + strings.Repeat("word ", 12) + "|\n| b | short |"
	wrapped, _ := ParseTable(raw).Lines(View{Width: 40, Height: 20})
	cut, limit := ParseTable(raw).Lines(View{Width: 40, Height: 20, NoWrap: true})
	if len(cut) != 4 || len(wrapped) <= len(cut) {
		t.Fatalf("NoWrap gave %d lines and wrapping %d, want 4 and more:\n%s", len(cut), len(wrapped), render(cut))
	}
	if limit.Row != 0 || !strings.Contains(render(cut), "~") {
		t.Errorf("limit %+v, want no rows to scroll and a cut cell ending in ~:\n%s", limit, render(cut))
	}
}

func TestTableNoWrapSaysACellWasCut(t *testing.T) {
	raw := "| a | b |\n|---|---|\n| 1 | " + strings.Repeat("long ", 10) + "|"
	for _, tc := range []struct {
		name string
		view View
		want bool
	}{
		{"cut", View{Width: 30, Height: 9, NoWrap: true}, true},
		{"wrapped is whole", View{Width: 30, Height: 9}, false},
		{"capped at 24 cells", View{Width: 80, Height: 9, NoWrap: true}, true},
	} {
		if _, limit := ParseTable(raw).Lines(tc.view); limit.Cut != tc.want {
			t.Errorf("%s: Cut = %v, want %v", tc.name, limit.Cut, tc.want)
		}
	}
}
