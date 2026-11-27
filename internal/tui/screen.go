package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

// barWidth is the cell a side column keeps for the bar between it and the reader.
const barWidth = 1

const (
	// statsMaxCols is the widest the stats column gets, bar included.
	statsMaxCols = 28

	// paneMinCols is the narrowest a pane may be squeezed before the panes
	// go back to the preset's places.
	paneMinCols = 3

	// keysRows is the height of the keys row.
	keysRows = 2

	// keysMinRows is the fewest rows above the status rows that leave room for
	// the keys row. It counts the title row too, so the keys row shows on the
	// same screen sizes whether or not a title is.
	keysMinRows = 8

	// titleMinRows is the fewest rows above the status rows that leave room for
	// the title row. Below it no preset has one, so presets never differ in it.
	titleMinRows = 5
)

const (
	// sectionRowMinHeight is the shortest screen that has the section row above
	// the progress row; below it the reader keeps the rows.
	sectionRowMinHeight = 5

	// messageRowMinHeight is the shortest screen that reserves the bottom row for
	// messages and the prompt. Below it there is no row to spare, so a message
	// takes the place of the progress row.
	messageRowMinHeight = 6
)

// statusRows is the rows the status takes at the bottom: the section, the
// progress and the message, fewer on a screen too short to spare them. The same
// in every preset, so switching presets cannot move the reader, and the same
// with or without a message, so a message cannot either.
func (m Model) statusRows() int {
	switch {
	case m.height >= messageRowMinHeight:
		return 3
	case m.height >= sectionRowMinHeight:
		return 2
	}
	return 1
}

// paneRows is the rows the panes get: the screen less the status rows and,
// when the document has a title to show and the screen is tall enough, the
// title row. The row is kept in every preset, blank in the ones that hide the
// title, so switching presets cannot move the reader. A host that sets no
// title, or turns it off, gets the row back.
func (m Model) paneRows() int {
	rows := m.height - m.statusRows()
	if m.opts.Title != "" && m.opts.TitleMode != TitleNone && rows >= titleMinRows {
		return rows - 1
	}
	return rows
}

// place lays the panes out on the rows above the status rows. A pane that
// does not fit the screen is left out, so a narrow screen gets the reader alone.
// Panes moved to places that leave one of them without room are drawn as the
// preset has them until the screen is big enough again.
func (m Model) place(paused bool) layout.Layout {
	if m.treeWanted() {
		return m.placeTree(true, m.treeBase(), paused)
	}
	// A feature other than the tree's own can draw a column of its width.
	cols := m.sideCols()
	return m.placeTree(cols > 0 && cols < m.width, cols+barWidth, paused)
}

// paneShown is which optional panes the screen has room for and shows.
func (m Model) paneShown(tree bool) layout.Shown {
	return layout.Shown{
		Tree:  tree,
		Stats: m.stats && m.width >= treeMinWidth,
		Keys:  m.keysOpen && !m.preset().Tabbed && m.height-m.statusRows() >= keysMinRows,
	}
}

// placeTree is place with the tree's column shown or not, treeWidth wide
// before any resizing. It does not ask the features for their columns, which
// themselves ask where the tree is.
func (m Model) placeTree(tree bool, treeWidth int, paused bool) layout.Layout {
	rows, shown := m.paneRows(), m.paneShown(tree)
	preset, dims := m.preset(), m.dims()
	dims.Tree = treeWidth
	// Each try gives up something: the moves, then the rules between rows.
	tries := []struct {
		arrange layout.Arrangement
		rule    int
	}{{m.arrange, dims.Rule}, {layout.Natural(), dims.Rule}, {layout.Natural(), 0}}
	var placed layout.Layout
	for _, try := range tries {
		d := dims
		d.Rule = try.rule
		var err error
		if placed, err = layout.Compute(preset.Arranged(shown, paused, d, try.arrange), m.width, rows); err != nil {
			return layout.Layout{{Slot: layout.SlotReader, Rect: layout.Rect{W: m.width, H: rows}}}
		}
		if !layout.Squeezed(placed, paneMinCols, layout.Rect{W: readerMinCols, H: readerMinRows}) {
			break
		}
	}
	return placed
}

// dims are the sizes the preset gives the optional panes, before any resizing.
func (m Model) dims() layout.Dims {
	return layout.Dims{Tree: m.treeBase(), Stats: min(m.width/4, statsMaxCols), Keys: keysRows, Rows: m.paneRows() / 2, Rule: 1}
}

// sideCols is the width of the column a feature draws beside the reader, or
// the whole screen's, or 0 for none. Asking for no rows costs no drawing.
func (m Model) sideCols() int {
	for _, f := range features {
		if f.side == nil {
			continue
		}
		if _, cols, found := f.side(m, 0); found {
			return cols
		}
	}
	return 0
}

// paused is whether the text is standing still, which is when a revealing
// preset shows its panes.
func (m Model) paused() bool { return !m.playing && !m.hold.Reading() }

// treeVisible is whether the tree column is drawn right now: not while a
// revealing preset is flowing.
func (m Model) treeVisible() bool {
	for _, p := range m.place(m.paused()) {
		if p.Slot == layout.SlotTree {
			return true
		}
	}
	return false
}

// sideRows is the height of the tree column, for the lists that scroll in it.
func (m Model) sideRows(spare int) int {
	for _, p := range m.place(true) {
		if p.Slot == layout.SlotTree {
			return p.Rect.H - spare
		}
	}
	return m.paneRows() - spare
}

// compose joins the panes into rows by their rectangles. A pane that is
// shorter than its rectangle leaves the rest of its row to what follows, so
// a gap between panes is blank. The last pane of a row is not padded.
func compose(placed layout.Layout, panes map[layout.Slot][]string, rows int) []string {
	out := make([]string, rows)
	cursor := make([]int, rows)
	for _, p := range placed {
		r := p.Rect
		for y := r.Y; y < min(r.Y+r.H, rows); y++ {
			line := ""
			if i := y - r.Y; i < len(panes[p.Slot]) {
				line = panes[p.Slot][i]
			}
			for ; cursor[y] < r.X; cursor[y]++ {
				out[y] += " "
			}
			out[y] += line
			cursor[y] += lipgloss.Width(line)
		}
	}
	return out
}
