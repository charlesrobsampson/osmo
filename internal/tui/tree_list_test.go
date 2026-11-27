package tui

import (
	"fmt"
	"strings"
	"testing"
)

func items(n int) []listItem {
	out := make([]listItem, n)
	for i := range out {
		out[i] = listItem{Text: fmt.Sprintf("item %d", i), Value: i}
	}
	return out
}

func TestListCenter500(t *testing.T) {
	const rows = 10
	for _, c := range []struct{ sel, top int }{
		{0, 0},     // clamped at the start
		{3, 0},     // too near the start to center
		{250, 245}, // centered: selected is row 5 of 10
		{496, 490}, // too near the end to center
		{499, 490}, // clamped at the end, no blank rows
	} {
		l := newList(items(500)).Resize(rows).Center(c.sel)
		if l.top != c.top || l.sel != c.sel {
			t.Errorf("Center(%d): top=%d sel=%d, want top=%d", c.sel, l.top, l.sel, c.top)
		}
		if l.sel < l.top || l.sel >= l.top+rows {
			t.Errorf("Center(%d): selection out of view", c.sel)
		}
	}
	// the selected row is in the middle of the drawn window
	v := newList(items(500)).Resize(rows).Center(250).View(20, rows, false)
	if !strings.HasPrefix(v[rows/2], "> item 250") {
		t.Errorf("middle row = %q", v[rows/2])
	}
}

func TestListScrollMinimal(t *testing.T) {
	l := newList(items(500)).Resize(10)
	for i := 0; i < 9; i++ {
		l = l.Move(1)
	}
	if l.top != 0 {
		t.Errorf("top = %d after moving within the window", l.top)
	}
	l = l.Move(1)
	if l.top != 1 || l.sel != 10 {
		t.Errorf("top=%d sel=%d, want 1 and 10", l.top, l.sel)
	}
	l = l.Move(-1000)
	if l.sel != 0 || l.top != 0 {
		t.Errorf("after Move(-1000): sel=%d top=%d", l.sel, l.top)
	}
	l = l.Move(1000)
	if l.sel != 499 || l.top != 490 {
		t.Errorf("after Move(1000): sel=%d top=%d", l.sel, l.top)
	}
}

func TestListShorterThanWindow(t *testing.T) {
	l := newList(items(3)).Resize(10).Center(2)
	if l.top != 0 {
		t.Errorf("top = %d", l.top)
	}
	v := l.View(12, 10, false)
	if len(v) != 10 || strings.TrimSpace(v[5]) != "" {
		t.Errorf("view = %q", v)
	}
}

func TestListViewShape(t *testing.T) {
	its := []listItem{
		{Text: "日本語のとても長い見出しです", Level: 1},
		{Text: "plain", Level: 0},
		{Text: "a very long heading that cannot fit in the column", Level: 3},
	}
	for _, color := range []bool{false, true} {
		l := newList(its).Resize(5).Highlight(1)
		v := l.View(14, 5, color)
		if len(v) != 5 {
			t.Fatalf("rows = %d", len(v))
		}
		for _, line := range v {
			if !color && cellWidth(line) != 14 {
				t.Errorf("width %d: %q", cellWidth(line), line)
			}
		}
	}
	v := newList(its).Resize(5).Highlight(1).View(14, 5, false)
	if v[0][0] != '>' || v[1][:2] != " *" {
		t.Errorf("markers: %q %q", v[0], v[1])
	}
}

func TestListEmptyAndTiny(t *testing.T) {
	l := newList(nil).Resize(3)
	if v := l.View(10, 3, false); len(v) != 3 {
		t.Errorf("empty view rows = %d", len(v))
	}
	if _, ok := l.Selected(); ok {
		t.Error("empty list has a selection")
	}
	l = l.Move(5).Center(2)
	if v := newList(items(4)).View(0, 3, false); v != nil {
		t.Errorf("zero width = %q", v)
	}
	if v := newList(items(4)).View(5, 0, false); v != nil {
		t.Errorf("zero rows = %q", v)
	}
}

func TestListViewDashes(t *testing.T) {
	for _, c := range []struct {
		name  string
		item  listItem
		width int
		want  string
	}{
		{"flat", listItem{Text: "plain"}, 12, "> plain     "},
		{"depth 1", listItem{Text: "Intro", Level: 1}, 12, "> - Intro   "},
		{"depth 2", listItem{Text: "Setup", Level: 2}, 12, "> -- Setup  "},
		{"depth 3", listItem{Text: "Details", Level: 3}, 12, "> --- Detai…"},
		{"depth 4", listItem{Text: "Deep", Level: 4}, 12, "> ---- Deep "},
		{"depth 5", listItem{Text: "Deeper", Level: 5}, 14, "> ----- Deeper"},
		{"long title cut after dashes", listItem{Text: "a very long heading", Level: 2}, 12, "> -- a very…"},
		{"wide title", listItem{Text: "日本語の見出し", Level: 1}, 12, "> - 日本語… "},
		{"dashes cut at narrow width", listItem{Text: "x", Level: 5}, 5, "> --…"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := newList([]listItem{c.item}).Resize(1).View(c.width, 1, false)[0]
			if got != c.want {
				t.Errorf("row = %q, want %q", got, c.want)
			}
		})
	}
}

func TestListViewNeverOverflows(t *testing.T) {
	for level := 0; level <= 6; level++ {
		for width := 1; width <= 16; width++ {
			it := listItem{Text: "日本語 title", Level: level}
			got := newList([]listItem{it}).Resize(1).View(width, 1, false)[0]
			if cellWidth(got) != width {
				t.Errorf("level %d width %d: %q is %d cells", level, width, got, cellWidth(got))
			}
		}
	}
}

func TestListCutRowEndsInEllipsis(t *testing.T) {
	l := newList([]listItem{{Text: "A long heading indeed"}, {Text: "Short"}}).Resize(2)
	for _, c := range []struct {
		name  string
		width int
		want  []string
	}{
		{"cut", 12, []string{"> A long he…", "  Short     "}},
		{"fits exactly", 23, []string{"> A long heading indeed", "  Short                 "[:23]}},
	} {
		got := l.View(c.width, 2, false)
		for i, want := range c.want {
			if got[i] != want {
				t.Errorf("%s: row %d = %q, want %q", c.name, i, got[i], want)
			}
		}
	}
}

func TestListRelativeNumbers(t *testing.T) {
	five := newList(items(5)).Resize(5).Numbered(true)
	for _, c := range []struct {
		name string
		l    list
		rows int
		want []string
	}{
		{"selection on the first", five, 5, []string{"> 0 item 0", "  1 item 1", "  2 item 2", "  3 item 3", "  4 item 4"}},
		{"selection moved", five.Move(2), 5, []string{"  2 item 0", "  1 item 1", "> 0 item 2", "  1 item 3", "  2 item 4"}},
		{"the highlight keeps its marker", five.Move(1).Highlight(3), 5, []string{"  1 item 0", "> 0 item 1", "  1 item 2", " *2 item 3", "  3 item 4"}},
		{"off draws no numbers", newList(items(3)).Resize(3), 3, []string{"> item 0", "  item 1", "  item 2"}},
		{"numbers follow the window as it scrolls", newList(items(30)).Resize(4).Numbered(true).Move(10), 4,
			[]string{"   3 item 7", "   2 item 8", "   1 item 9", ">  0 item 10"}},
		{"three digit column", newList(items(120)).Resize(2).Numbered(true).Move(1), 2,
			[]string{"    1 item 0", ">   0 item 1"}},
		{"a cut heading keeps its number and ends in an ellipsis",
			newList([]listItem{{Text: "A long heading indeed", Level: 1}}).Resize(1).Numbered(true), 1,
			[]string{"> 0 - A long …"}},
	} {
		got := c.l.View(14, c.rows, false)
		for i := range got {
			if got[i] = strings.TrimRight(got[i], " "); got[i] != c.want[i] {
				t.Errorf("%s: row %d = %q, want %q", c.name, i, got[i], c.want[i])
			}
		}
	}
}
