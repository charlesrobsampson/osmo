package tui

import (
	"fmt"
	"strings"
	"testing"
)

const wideTable = "| name | description | qty |\n|:--|--|--:|\n| apple | " + "a fruit that grows on trees in orchards" + " | 3 |\n| 日本語 | 果物 | 12 |\n| | | |\n"

// scrollTable has five columns: at 30 cells it cannot fit even at the narrowest
// column width, so it scrolls sideways.
const scrollTable = "| name | kind | note | more | qty |\n|:--|--|--|--|--:|\n| appleseed | fruitful | in orchards | green leaf | 3 |\n| 日本語日本 | 果物果物 | 日本語日本 | 果物果物 | 12 |\n"

func tallTable() string {
	var sb strings.Builder
	sb.WriteString("| n | v |\n|---|---|\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&sb, "| row%02d | v%02d |\n", i, i)
	}
	return sb.String()
}

func longCode() string {
	return "```go\nfunc main() {\n\tprintln(\"" + strings.Repeat("abcdefghij", 12) + "\") // end\n}\n```\n"
}

func TestOpenTableIsAGrid(t *testing.T) {
	m := key(t, newBlockTest(t, wideTable), bKey)
	got := m.Render()
	for _, want := range []string{"name ", " | ", "-+-", "日本語", "果物", "  3"} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "|:--") || strings.Contains(got, "|---") {
		t.Errorf("the source's delimiter row should be gone:\n%s", got)
	}
}

func TestOpenTableScrolls(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		keys  string
		want  string
		wants []string
		not   string
	}{
		{"j moves the rows, the header stays", tallTable(), "jjjjjjjjjj", "row11", nil, "row01"},
		{"j stops at the last row", tallTable(), strings.Repeat("j", 80), "row30", nil, "row20"},
		{"k comes back", tallTable(), "jjjk", "row03", nil, "row01"},
		{"l shows the columns to the right", scrollTable, "ll", "qty", nil, "name"},
		{"l stops at the last column", scrollTable, "llllll", "qty", nil, "name"},
		{"h comes back", scrollTable, "lh", "name", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newBlockTest(t, tc.text)
			m = resize(t, m, 30, 10)
			m = key(t, m, bKey)
			for _, r := range tc.keys {
				m, _ = send(t, m, press(r))
			}
			got := m.Render()
			if !strings.Contains(got, tc.want) || tc.not != "" && strings.Contains(got, tc.not) {
				t.Errorf("want %q, not %q:\n%s", tc.want, tc.not, got)
			}
			if tc.text == tallTable() && !strings.Contains(got, "n     | v") {
				t.Errorf("the header should stay:\n%s", got)
			}
		})
	}
}

func TestOpenCodeWrapsLongLines(t *testing.T) {
	m := resize(t, newBlockTest(t, "```go\nfunc main() {\n\tprintln(\"one two three four five\") // end\n}\n```\n"), 30, 10)
	m = key(t, m, bKey)
	got := m.Render()
	if !strings.Contains(got, "1 | func main() {") || !strings.Contains(got, "3 | }") {
		t.Fatalf("line numbers:\n%s", got)
	}
	if !strings.Contains(got, "// end") || strings.Contains(got, "~") {
		t.Fatalf("the long line should wrap, nothing cut:\n%s", got)
	}
	if n := strings.Count(got, "2 |"); n != 1 {
		t.Errorf("line 2 should be numbered once:\n%s", got)
	}
}

func TestHLDoNothingInCode(t *testing.T) {
	m := key(t, resize(t, newBlockTest(t, longCode()), 30, 10), bKey)
	want, pos := m.Render(), m.engine.Pos()
	for _, r := range "hlhhll" {
		m, _ = send(t, m, press(r))
	}
	if got := m.Render(); got != want || m.engine.Pos() != pos {
		t.Errorf("h and l should change nothing in code:\n%s\n--- was\n%s", got, want)
	}
}

func TestCodeScrollsByDisplayRows(t *testing.T) {
	src := "```\n" + strings.Repeat("alpha beta gamma delta ", 8) + "\nlast line\n```\n"
	m := key(t, resize(t, newBlockTest(t, src), 40, 6), bKey)
	if got := m.Render(); strings.Contains(got, "last line") || !strings.Contains(got, "jk scroll") {
		t.Fatalf("the end should be below, with the hint:\n%s", got)
	}
	m, _ = send(t, m, press('j'))
	if got := m.Render(); strings.Contains(got, "1 |") {
		t.Errorf("one j should scroll one display row, off the number:\n%s", got)
	}
	for i := 0; i < 40; i++ {
		m, _ = send(t, m, press('j'))
	}
	if got := m.Render(); !strings.Contains(got, "2 | last line") {
		t.Errorf("j should reach the last row:\n%s", got)
	}
	end := m.Render()
	m, _ = send(t, m, press('k'))
	if got := m.Render(); got == end {
		t.Errorf("k should come back a row:\n%s", got)
	}
}

func TestCodeRewrapsOnResize(t *testing.T) {
	src := "```\n" + strings.Repeat("alpha beta gamma ", 4) + "\n```\n"
	m := key(t, resize(t, newBlockTest(t, src), 30, 12), bKey)
	narrow := strings.Count(m.Render(), "  | ")
	m = resize(t, m, 70, 12)
	if wide := strings.Count(m.Render(), "  | "); wide >= narrow {
		t.Errorf("a wider pane should need fewer continuation rows: %d then %d", narrow, wide)
	}
}

func TestCodeNeverOverflowsAnyWidth(t *testing.T) {
	src := "```go\n\tfunc f() { return \"日本語 and a long string\" } // a comment that runs on\n\nx\n```\n"
	for _, color := range []bool{false, true} {
		for w := 1; w <= 40; w++ {
			m := key(t, resize(t, newBlockTest(t, src, Options{Color: color}), w, 8), bKey)
			for _, l := range strings.Split(m.Render(), "\n") {
				if got := cellWidth(stripSGR(l)); got > w {
					t.Fatalf("color=%v width %d: row of %d cells %q", color, w, got, l)
				}
			}
		}
	}
}

func TestHLKeepJumpingSentencesWhenNothingIsOpen(t *testing.T) {
	m := newBlockTest(t, "one two.\n\n| a |\n|---|\n| 1 |\n\nthree four.\n")
	m, _ = send(t, m, press('l'))
	if m.engine.Pos() != 2 {
		t.Errorf("l moved to %d", m.engine.Pos())
	}
}

func TestOpenBlockLabelSaysWhatScrolls(t *testing.T) {
	wide := "| " + strings.Repeat(strings.Repeat("x", 20)+" | ", 11) + "z |\n|" + strings.Repeat("---|", 12) + "\n| 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 |\n"
	m := resize(t, newBlockTest(t, wide), 70, 10)
	if got := key(t, m, bKey).Render(); !strings.Contains(got, "hjkl") {
		t.Errorf("a table wider than the screen should say how to scroll:\n%s", got)
	}
	m = resize(t, newBlockTest(t, "| a |\n|---|\n| 1 |\n"), 60, 10)
	if got := key(t, m, bKey).Render(); strings.Contains(got, "hjkl") {
		t.Errorf("a table that fits has nothing to scroll:\n%s", got)
	}
}

func TestOpenBlockColors(t *testing.T) {
	m := newBlockTest(t, "```go\nreturn 1 // x\n```\n\n| a | b |\n|---|---|\n| 1 | 2 |\n", Options{Color: true})
	m = resize(t, m, 40, 10)
	m = key(t, m, bKey)
	got := m.Render()
	if !strings.Contains(got, "\x1b[") || stripSGR(got) == got {
		t.Fatalf("color on should style the code:\n%q", got)
	}
	if !strings.Contains(stripSGR(got), "1 │ return 1 // x") {
		t.Errorf("unicode gutter:\n%s", stripSGR(got))
	}
	for _, l := range strings.Split(got, "\n") {
		if w := cellWidth(stripSGR(l)); w > 40 {
			t.Errorf("line of %d cells: %q", w, l)
		}
	}
	m = key(t, key(t, m, space), bKey)
	if got := stripSGR(m.Render()); !strings.Contains(got, "a │ b") || !strings.Contains(got, "─┼─") {
		t.Errorf("unicode table:\n%s", got)
	}
}

func TestOpenBlockPlainIsASCIIAndUnstyled(t *testing.T) {
	for _, src := range []string{longCode(), wideTable} {
		m := key(t, resize(t, newBlockTest(t, src), 30, 10), bKey)
		got := m.Render()
		if strings.Contains(got, "\x1b") {
			t.Errorf("plain output has escapes:\n%q", got)
		}
		for _, l := range strings.Split(got, "\n")[1:] {
			if strings.ContainsAny(l, "│─┼…") {
				t.Errorf("plain line is not ASCII: %q", l)
			}
		}
	}
}

func wrapCode() string {
	return "```go\n// the quick brown fox jumps over the lazy dog and keeps running\n" +
		"\t\tif ok { return fmt.Sprintf(\"%s is a long string\", name) }\n" +
		strings.Repeat("x", 40) + "\n\n日本語日本語日本語日本語日本語日本語\n" +
		"        " + strings.Repeat("y", 30) + "\n```\n"
}

func TestOpenBlockGoldens(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		color     bool
		w, h      int
	}{
		{"table_plain", wideTable, false, 30, 9},
		{"table_color", wideTable, true, 30, 9},
		{"code_plain", longCode(), false, 30, 9},
		{"code_color", longCode(), true, 30, 9},
		{"code_wrap_plain", wrapCode(), false, 30, 20},
		{"code_wrap_color", wrapCode(), true, 30, 20},
		{"table_narrow", wideTable, false, 12, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := key(t, resize(t, newBlockTest(t, tc.src, Options{Color: tc.color}), tc.w, tc.h), bKey)
			golden(t, "testdata/block_"+tc.name+".golden", m.Render()+"\n")
		})
	}
}

func TestScrollReachesTheEndBesideAPane(t *testing.T) {
	table := "| a1111111111 | b2222222222 | c3333333333 | d4444444444 | e5555555555 | last |\n|---|---|---|---|---|---|\n| 1 | 2 | 3 | 4 | 5 | 6 |\n"
	tests := []struct {
		name, src, keys, want string
	}{
		{"table columns", table, strings.Repeat("l", 8), "last"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := newBlockTest(t, tc.src)
			m = resize(t, m, 80, 12)
			m.stats = true
			m = key(t, m, bKey)
			if rows, width := m.readerSize(); width >= 80 {
				t.Fatalf("the reader should be narrower than the screen, got %dx%d", width, rows)
			}
			for _, r := range tc.keys {
				m, _ = send(t, m, press(r))
			}
			if got := m.Render(); !strings.Contains(got, tc.want) {
				t.Errorf("the end should be reachable beside the stats pane:\n%s", got)
			}
		})
	}
}

func TestTableFitsBesideTreeAndInfo(t *testing.T) {
	src := "# Notes\n\n| name | note | owner |\n|---|---|---|\n| alpha | " + strings.Repeat("a long note ", 4) + "end | sam |\n| beta | short | kim |\n\nafter.\n"
	for _, color := range []bool{false, true} {
		name := "plain"
		if color {
			name = "color"
		}
		t.Run(name, func(t *testing.T) {
			m := resize(t, newBlockTest(t, src, Options{Color: color}), 64, 14)
			m.treeOpen, m.treeFocus, m.stats = true, true, true
			m = atBlock(t, resize(t, m, 64, 14), 0)
			if _, width := m.readerSize(); width >= 40 {
				t.Fatalf("the reader should be narrow, got %d", width)
			}
			m = key(t, m, bKey)
			golden(t, "testdata/block_table_tree_info_"+name+".golden", m.Render()+"\n")
		})
	}
}
