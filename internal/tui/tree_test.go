package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func tkey(t *testing.T, m Model, text string) Model {
	t.Helper()
	msg := tea.KeyPressMsg{Code: rune(text[0]), Text: text}
	switch text {
	case "enter":
		msg = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "down":
		msg = tea.KeyPressMsg{Code: tea.KeyDown}
	case "up":
		msg = tea.KeyPressMsg{Code: tea.KeyUp}
	}
	m, _ = send(t, m, msg)
	return m
}

func tsize(t *testing.T, m Model, w, h int) Model {
	t.Helper()
	m, _ = send(t, m, tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

const mdDoc = "# One\n\nalpha beta.\n\n## Two\n\ngamma delta.\n\n# Three\n\nepsilon zeta.\n"

func TestTreeItemsHeadings(t *testing.T) {
	m, _, _ := newTestMD(t, mdDoc)
	its := m.treeItems
	if len(its) != 3 || its[0].Text != "One" || its[1].Text != "Two" || its[0].Level != 1 || its[1].Level != 2 {
		t.Fatalf("items = %+v", its)
	}
}

func TestTreeItemsParagraphFallback(t *testing.T) {
	m, _, _ := newTest(t, "The first few words of this paragraph go on.\n\nShort one here.\n\n")
	its := m.treeItems
	if len(its) != 2 {
		t.Fatalf("items = %+v", its)
	}
	if its[0].Text != "The first few words of..." {
		t.Errorf("long paragraph = %q", its[0].Text)
	}
	if its[1].Text != "Short one here." || its[1].Value != 9 {
		t.Errorf("short paragraph = %+v", its[1])
	}
	m, _, _ = newTest(t, "")
	if len(m.treeItems) != 0 {
		t.Errorf("empty doc items = %+v", m.treeItems)
	}
	m, _, _ = newTest(t, "one two three four five")
	if m.treeItems[0].Text != "one two three four five" {
		t.Errorf("exactly five words = %q", m.treeItems[0].Text)
	}
}

func TestCurrentItem(t *testing.T) {
	its := []listItem{{Value: 2}, {Value: 5}}
	for pos, want := range map[int]int{0: -1, 1: -1, 2: 0, 4: 0, 5: 1, 99: 1} {
		if got := currentItem(its, pos); got != want {
			t.Errorf("currentItem(%d) = %d, want %d", pos, got, want)
		}
	}
}

func TestTreeToggleAndRender(t *testing.T) {
	m, _, _ := newTestMD(t, mdDoc)
	for _, w := range []int{80, 40} {
		m = tsize(t, m, w, 12)
		m = tkey(t, m, "t")
		if !m.treeOpen {
			t.Fatal("t did not open the tree")
		}
		lines := strings.Split(m.Render(), "\n")
		if len(lines) != 12 {
			t.Errorf("w=%d: %d lines", w, len(lines))
		}
		for _, l := range lines {
			if cellWidth(l) > w {
				t.Errorf("w=%d: line too wide: %q", w, l)
			}
		}
		if shown := m.treeShown(); shown != (w >= treeMinWidth) {
			t.Errorf("w=%d: tree shown = %v", w, shown)
		}
		if has := strings.Contains(lines[0], "One"); has != (w >= treeMinWidth) {
			t.Errorf("w=%d: first row %q", w, lines[0])
		}
		m = tkey(t, m, "t")
		if m.treeOpen {
			t.Error("t did not close the tree")
		}
	}
}

func TestTreeSelectionMovesReader(t *testing.T) {
	m, e, _ := newTestMD(t, mdDoc)
	m = tsize(t, m, 80, 12)
	m = tkey(t, m, "t")
	m = tkey(t, m, "j")
	m = tkey(t, m, "down")
	m = tkey(t, m, "up")
	m = tkey(t, m, "enter")
	want := m.treeItems[1].Value
	if e.Pos() != want {
		t.Fatalf("pos = %d, want %d", e.Pos(), want)
	}
	if !m.treeOpen {
		t.Error("enter closed the pane")
	}
	if got := m.headingAt(e.Pos()); got != "Two" {
		t.Errorf("heading = %q", got)
	}
	if m.tree.hi != 1 {
		t.Errorf("highlight = %d", m.tree.hi)
	}
}

func TestTreeEnterStopsPlay(t *testing.T) {
	m, _, _ := newTestMD(t, mdDoc)
	m = tsize(t, m, 80, 12)
	m, _ = send(t, m, space)
	if !m.Playing() {
		t.Fatal("not playing")
	}
	m = tkey(t, m, "t")
	m = tkey(t, m, "j")
	m = tkey(t, m, "enter")
	if m.Playing() {
		t.Error("still playing after a jump")
	}
}

func TestTreeKeysOnlyWhileShown(t *testing.T) {
	m, e, _ := newTestMD(t, mdDoc)
	m = tsize(t, m, 80, 12)
	m = tkey(t, m, "l") // sentence next works with the tree closed
	if e.Pos() == 0 {
		t.Fatal("l did not move")
	}
	m = tkey(t, m, "t")
	before := e.Pos()
	m = tkey(t, m, "l") // not a tree key: still reaches the reader
	if e.Pos() == before {
		t.Error("l was swallowed by the tree")
	}
	m = tkey(t, m, "esc")
	if m.treeOpen {
		t.Error("esc did not close the tree")
	}
}

func TestTreeFollowsReading500(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&sb, "# H%d\n\nword%d.\n\n", i, i)
	}
	m, e, _ := newTestMD(t, sb.String())
	m = tsize(t, m, 80, 12)
	m = tkey(t, m, "G")
	m = tkey(t, m, "t")
	if m.tree.hi != 499 || m.tree.sel != 499 || m.tree.top != 500-10 {
		t.Errorf("at end: hi=%d sel=%d top=%d", m.tree.hi, m.tree.sel, m.tree.top)
	}
	e.Seek(0)
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 12})
	m = tkey(t, m, "t")
	m = tkey(t, m, "t")
	if m.tree.top != 0 {
		t.Errorf("top = %d", m.tree.top)
	}
}

func TestTreeOpenKeepsMultiKeySequences(t *testing.T) {
	m, e, _ := newTestMD(t, mdDoc)
	m = tsize(t, m, 80, 12)
	e.Seek(6)
	m = tkey(t, m, "t")
	m = tkey(t, m, "g")
	m = tkey(t, m, "g")
	if e.Pos() != 0 {
		t.Errorf("gg with the tree open: pos = %d, want 0", e.Pos())
	}
}

func TestTreeRowsShowMarkersBesideDashes(t *testing.T) {
	m, _, _ := newTestMD(t, mdDoc)
	m = tsize(t, m, 80, 12)
	m = tkey(t, m, "t")
	m = tkey(t, m, "j")
	lines := strings.Split(m.Render(), "\n")
	for i, want := range []string{" *- One", "> -- Two", "  - Three"} {
		if !strings.HasPrefix(lines[i], want) {
			t.Errorf("row %d = %q, want prefix %q", i, lines[i], want)
		}
	}
}
