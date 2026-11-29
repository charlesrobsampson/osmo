package tui

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
)

const (
	// fallbackWords is how many words of a paragraph name it in the tree when
	// the document has no headings.
	fallbackWords = 5

	// treeMinWidth is the narrowest screen that shows the tree; below it the
	// reader keeps the whole width.
	treeMinWidth = 60

	// treeMaxCols is the widest the tree column gets before the headings ask
	// for more; it never takes more than a third of the screen.
	treeMaxCols = 30
)

// treeItems is the list for the tree pane: the headings, marked by level, or
// when there are none the first words of each paragraph. Value is the position
// of the first word of the section.
func treeItems(d *doc.Document) []listItem {
	if d.HeadingCount() > 0 {
		items := make([]listItem, 0, d.HeadingCount())
		for _, h := range d.Headings() {
			items = append(items, listItem{Text: h.Title, Level: h.Level, Value: h.Pos})
		}
		return items
	}
	var items []listItem
	for _, p := range d.Paragraphs() {
		if p.End <= p.Start || p.Start >= d.WordCount() {
			continue
		}
		end := min(p.End, d.WordCount())
		n := min(end-p.Start, fallbackWords)
		words := make([]string, n)
		for i := range words {
			words[i] = d.WordText(p.Start + i)
		}
		text := strings.Join(words, " ")
		if end-p.Start > fallbackWords {
			text += "..."
		}
		items = append(items, listItem{Text: text, Value: p.Start})
	}
	return items
}

// widestLabel is the cells of the longest row of items, markers not counted.
func widestLabel(items []listItem) int {
	widest := 0
	for _, it := range items {
		widest = max(widest, cellWidth(it.label()))
	}
	return widest
}

// currentItem is the last item at or before pos, or -1 before the first.
func currentItem(items []listItem, pos int) int {
	return sort.Search(len(items), func(i int) bool { return items[i].Value > pos }) - 1
}

// treeWanted is whether a column is wanted for the tree, the search results or
// the marks: one of them is open and the screen is wide enough.
func (m Model) treeWanted() bool {
	return (m.treeOpen || m.search.open || m.marks.open) && m.width >= treeMinWidth
}

// slotCols is the width of the side column, or 0 when the screen is too narrow
// or none of the tree, the search results and the marks list are open. It is
// what the tree's rectangle leaves after the bar.
func (m Model) slotCols() int {
	if !m.treeWanted() {
		return 0
	}
	for _, p := range m.placeTree(true, m.treeBase(), true) {
		if p.Slot == layout.SlotTree {
			return max(p.Rect.W-barWidth, 0)
		}
	}
	return 0
}

// treeBase is the width the preset gives the tree pane, bar included: wide
// enough for the longest heading, and its number, when the screen has the room.
func (m Model) treeBase() int {
	return min(m.width/3, max(treeMaxCols, m.treeLabelCells+listMarkCells+m.tree.numberCells())) + barWidth
}

// treeShown reports whether the tree is on screen and has the keys: a tree a
// preset shows leaves j and k to the reader until t asks for it. Search
// results take its slot while they are open.
func (m Model) treeShown() bool {
	return m.treeOpen && m.treeFocus && !m.search.open && m.slotCols() > 0 && m.treeVisible()
}

// toggleTreeFocus moves the keys between the tree and the reader and leaves
// the pane open. A closed tree opens with the keys and selects the section
// being read.
func (m *Model) toggleTreeFocus() {
	m.endHold()
	if m.treeOpen {
		m.treeFocus = !m.treeFocus
		return
	}
	m.treeOpen, m.treeFocus = true, true
	m.treeCur = -2 // force syncTree to select and center
}

func (m *Model) closeTree() {
	m.endHold()
	m.treeOpen, m.treeFocus = false, false
}

// syncTree keeps the list's highlight on the section being read. When the
// section changes the selection and window follow it.
func (m *Model) syncTree() {
	pos := m.engine.Pos()
	cur := currentItem(m.treeItems, pos)
	if cur != m.treeSeen {
		// Reading on into a collapsed section keeps it collapsed; a jump into
		// one opens it so the marker is on screen.
		reading := pos == m.treeSeenPos+1 && m.rowOf(cur) == m.rowOf(m.treeSeen)
		if row := m.rowOf(cur); row >= 0 && m.treeRows[row] != cur && !reading {
			m.expandAbove(cur)
		}
		m.treeSeen = cur
	}
	m.treeSeenPos = pos
	if cur == m.treeCur {
		return
	}
	m.treeCur = cur
	row := m.rowOf(cur)
	m.tree = m.tree.Highlight(row)
	if row >= 0 {
		m.tree = m.tree.Center(row)
	}
}

// openTreeItem reads on from the selected entry, paused.
func (m *Model) openTreeItem() {
	if it, ok := m.tree.Selected(); ok {
		m.stop()
		m.endHold()
		m.engine.Seek(it.Value)
	}
}

// treeKey handles a key while the tree has the keys. handled is false for keys
// the reader should still see (play, quit, speed).
func (m Model) treeKey(name string) (Model, bool) {
	switch name {
	case "j", "down":
		m.tree = m.tree.Move(max(m.matcher.Typed(), 1))
	case "k", "up":
		m.tree = m.tree.Move(-max(m.matcher.Typed(), 1))
	case "enter":
		m.openTreeItem()
	case "x":
		if m.keymap["x"] != "" {
			return m, false // the user's own binding of x wins
		}
		m.foldAction(keys.FoldToggle)
	case "esc":
		m.closeTree()
	default:
		return m, false
	}
	return m, true
}

func init() {
	register(feature{name: "tree",
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			// j and k after ctrl+w are the chord's, not the list's.
			if !m.treeShown() || m.matcher.Pending() {
				return m, nil, false
			}
			next, ok := m.treeKey(keyName(msg))
			return next, nil, ok
		},
		modal: func(m Model) bool { return m.treeShown() },
		side: func(m Model, rows int) ([]string, int, bool) {
			cols := m.slotCols()
			if cols == 0 || m.search.open {
				return nil, 0, false
			}
			title := padCells("  Tree  [Reader]", cols)
			if m.treeFocus {
				title = padCells("  [Tree]  Reader", cols)
			}
			if m.opts.Color {
				title = lipgloss.NewStyle().Bold(m.treeFocus).Underline(m.treeFocus).Render(title)
			}
			return append([]string{title}, m.tree.View(cols, rows-1, m.opts.Color)...), cols, true
		},
		sync: func(m Model) Model {
			m.tree = m.tree.Numbered(m.opts.TreeNumbers).
				NumberColors(m.opts.Theme.TreeNumbers, m.opts.Theme.TreeNumberCurrent).
				Resize(m.sideRows(1))
			m.syncTree()
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Tree: func(m *Model) tea.Cmd {
				m.toggleTreeFocus()
				return nil
			},
			keys.TreeClose: func(m *Model) tea.Cmd {
				m.closeTree()
				return nil
			},
		}})
}
