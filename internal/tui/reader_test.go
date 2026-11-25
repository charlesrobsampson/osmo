package tui

import (
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/render"
)

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func TestViewShape(t *testing.T) {
	for _, sz := range [][2]int{{40, 9}, {80, 24}, {20, 3}, {5, 2}, {30, 1}, {1, 1}} {
		m, _, _ := newTest(t, "internationalization is long")
		m = resize(t, m, sz[0], sz[1])
		lines := strings.Split(m.View(), "\n")
		if len(lines) != sz[1] {
			t.Errorf("%v: %d lines, want %d", sz, len(lines), sz[1])
		}
		for _, l := range lines {
			if w := cellWidth(l); w > sz[0] {
				t.Errorf("%v: line of %d cells: %q", sz, w, l)
			}
		}
	}
	m, _, _ := newTest(t, "word")
	m = resize(t, m, 0, 0)
	if v := m.View(); v != "" {
		t.Errorf("zero size view %q, want empty", v)
	}
}

func TestPivotColumnAndMiddle(t *testing.T) {
	m, _, _ := newTest(t, "reading")
	lines := strings.Split(m.View(), "\n") // 9 rows: 8 reader rows, then status
	mid := -1
	for i, l := range lines[:8] {
		if strings.Contains(l, "reading") {
			mid = i
		}
	}
	if mid != 3 && mid != 4 {
		t.Fatalf("word on row %d of 8, want the middle:\n%s", mid, m.View())
	}
	col := render.PivotColumn(40)
	idx := strings.Index(lines[mid], "reading")
	if want := col - render.PivotIndex("reading"); idx != want {
		t.Errorf("word starts at column %d, want %d", idx, want)
	}
	if lines[mid-1][col] != '|' || lines[mid+1][col] != '|' {
		t.Errorf("guide marks not on the pivot column:\n%s", m.View())
	}
}

func TestPlainWithoutColor(t *testing.T) {
	m, _, _ := newTest(t, "reading is fun")
	if strings.Contains(m.View(), "\x1b") {
		t.Errorf("escape codes with Options{} (no color):\n%q", m.View())
	}
}

func TestColorOption(t *testing.T) {
	m, e, _ := newTest(t, "reading is fun")
	m = New(m.doc, e, Options{Color: true})
	m = resize(t, m, 40, 9)
	if !strings.Contains(m.View(), "\x1b[") {
		t.Errorf("no escape codes with Color on:\n%q", m.View())
	}
}

func TestWordShownFollowsPosition(t *testing.T) {
	m, e, _ := newTest(t, "alpha beta gamma")
	e.Seek(1)
	if !contains(m.View(), "beta") {
		t.Errorf("beta not shown at position 1:\n%s", m.View())
	}
}
