package tui

import (
	"slices"
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

// foldable reports whether heading i has sub-sections.
func foldable(d *doc.Document, i int) bool {
	h, _ := d.Heading(i)
	next, ok := d.Heading(i + 1)
	return ok && next.Level > h.Level
}

// foldsAt is the collapsed headings for the saved positions of their first
// words; a position that is no longer a section with sub-sections is dropped.
func foldsAt(d *doc.Document, positions []int) map[int]bool {
	closed := map[int]bool{}
	for i := range d.HeadingCount() {
		if h, _ := d.Heading(i); foldable(d, i) && slices.Contains(positions, h.Pos) {
			closed[i] = true
		}
	}
	return closed
}

// sectionWords is the words of each heading's section, its sub-sections included.
func sectionWords(d *doc.Document) []int {
	words := make([]int, d.HeadingCount())
	var open []int
	finish := func(i, at int) {
		h, _ := d.Heading(i)
		words[i] = at - h.Pos
	}
	for i := range d.HeadingCount() {
		h, _ := d.Heading(i)
		for len(open) > 0 {
			top, _ := d.Heading(open[len(open)-1])
			if top.Level < h.Level {
				break
			}
			finish(open[len(open)-1], h.Pos)
			open = open[:len(open)-1]
		}
		open = append(open, i)
	}
	for _, i := range open {
		finish(i, d.WordCount())
	}
	return words
}

// foldRows draws the tree with the sections in closed collapsed. It returns
// the rows, with their fold markers and the size of the sections they hide, and
// the item each row stands for. A document without headings has nothing to fold.
func foldRows(d *doc.Document, items []listItem, closed map[int]bool, color bool) (rows []listItem, at []int) {
	open, shut := '▾', '▸'
	if !color {
		open, shut = '-', '+'
	}
	count := sectionWords(d)
	anyFoldable := false
	for i := range d.HeadingCount() {
		anyFoldable = anyFoldable || foldable(d, i)
	}
	hidingBelow := 0 // the level of the collapsed section whose sub-sections are being skipped
	for i, it := range items {
		h, isHeading := d.Heading(i)
		if hidingBelow > 0 && isHeading && h.Level > hidingBelow {
			continue
		}
		hidingBelow = 0
		if anyFoldable && isHeading {
			switch {
			case !foldable(d, i):
				it.Fold = ' '
			case closed[i]:
				it.Fold = shut
				it.Text += " (" + words(count[i]) + ")"
				hidingBelow = h.Level
			default:
				it.Fold = open
			}
		}
		rows, at = append(rows, it), append(at, i)
	}
	return rows, at
}

// rebuildTree redraws the tree's rows from the items and the collapsed
// sections. The selection stays on its row, or moves to the collapsed section
// that now holds it.
func (m *Model) rebuildTree() {
	selected := -1
	if m.tree.sel < len(m.treeRows) {
		selected = m.treeRows[m.tree.sel]
	}
	var rows []listItem
	rows, m.treeRows = foldRows(m.doc, m.treeItems, m.folds, m.opts.Color)
	if !m.timesShown() {
		for i := range rows {
			rows[i].Time = ""
		}
	}
	m.treeLabelCells = widestLabel(rows)
	m.tree = m.tree.SetItems(rows).Highlight(m.rowOf(m.treeCur))
	if selected >= 0 {
		m.tree = m.tree.Select(max(m.rowOf(selected), 0))
	}
}

// rowOf is the row that stands for item: its own when it is shown, else the
// collapsed section that hides it. -1 when there is none.
func (m Model) rowOf(item int) int {
	return sort.Search(len(m.treeRows), func(r int) bool { return m.treeRows[r] > item }) - 1
}

// expandAbove opens every collapsed section that holds heading i.
func (m *Model) expandAbove(i int) {
	for p := m.heading(i).Parent; p >= 0; p = m.heading(p).Parent {
		delete(m.folds, p)
	}
	m.foldsChanged()
}

// foldsChanged redraws the tree and queues the collapsed sections to be saved
// with the position.
func (m *Model) foldsChanged() {
	m.marks.data.Folds = m.marks.data.Folds[:0:0]
	for i := range m.folds {
		m.marks.data.Folds = append(m.marks.data.Folds, m.heading(i).Pos)
	}
	slices.Sort(m.marks.data.Folds)
	m.marks.saved = false
	m.rebuildTree()
}

// focusItem is the section the section keys act on: the selected row while the
// tree has the keys, else the one being read.
func (m Model) focusItem() int {
	if m.treeShown() && m.tree.sel < len(m.treeRows) {
		return m.treeRows[m.tree.sel]
	}
	if m.doc.HeadingCount() == 0 {
		return -1
	}
	return currentItem(m.treeItems, m.engine.Pos())
}

// foldedItem is the section the fold keys act on: focusItem, or the collapsed
// section that holds it when it is hidden.
func (m Model) foldedItem() int {
	i := m.focusItem()
	if row := m.rowOf(i); row >= 0 && !m.treeShown() {
		return m.treeRows[row]
	}
	return i
}

// foldAction does one of the fold actions; it says so when there is nothing
// for it to act on.
func (m *Model) foldAction(a keys.Action) {
	switch a {
	case keys.FoldOpenAll:
		clear(m.folds)
		m.foldsChanged()
		return
	case keys.FoldCloseAll:
		for i := range m.doc.HeadingCount() {
			if foldable(m.doc, i) {
				m.folds[i] = true
			}
		}
		m.foldsChanged()
		return
	}
	i := m.foldedItem()
	if i < 0 || m.doc.HeadingCount() == 0 {
		m.say("no sections to fold")
		return
	}
	switch {
	case a == keys.FoldOpen && m.folds[i]:
		delete(m.folds, i)
	case a == keys.FoldOpen:
		m.say("nothing to open here")
		return
	case a == keys.FoldToggle && m.folds[i]:
		delete(m.folds, i)
	default:
		// Closing from a section with no sub-sections, or one already closed,
		// closes the section that holds it, as in vim.
		for ; i >= 0 && (!foldable(m.doc, i) || m.folds[i]); i = m.heading(i).Parent {
		}
		if i < 0 {
			m.say("nothing to collapse here")
			return
		}
		m.folds[i] = true
	}
	m.foldsChanged()
}

func init() {
	fold := func(a keys.Action) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			m.foldAction(a)
			return nil
		}
	}
	register(feature{name: "fold", actions: map[keys.Action]func(*Model) tea.Cmd{
		keys.FoldToggle:   fold(keys.FoldToggle),
		keys.FoldClose:    fold(keys.FoldClose),
		keys.FoldOpen:     fold(keys.FoldOpen),
		keys.FoldOpenAll:  fold(keys.FoldOpenAll),
		keys.FoldCloseAll: fold(keys.FoldCloseAll),
	}})
}
