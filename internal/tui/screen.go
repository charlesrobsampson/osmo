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
func (m Model) place(paused bool) layout.Layout {
	rows := m.paneRows()
	cols := m.sideCols()
	shown := layout.Shown{
		Tree:  cols > 0 && cols < m.width,
		Stats: m.stats && m.width >= treeMinWidth,
		Keys:  m.keysOpen && m.height-m.statusRows() >= keysMinRows,
	}
	dims := m.dims()
	// The side column already counts the growth, which Arranged adds itself.
	dims.Tree = cols + barWidth - m.arrange.Grow[layout.SlotTree]
	placed, err := layout.Compute(m.preset().Arranged(shown, paused, dims, m.arrange), m.width, rows)
	if err != nil {
		return layout.Layout{{Slot: layout.SlotReader, Rect: layout.Rect{W: m.width, H: rows}}}
	}
	return placed
}

// dims are the sizes the preset gives the optional panes, before any resizing.
func (m Model) dims() layout.Dims {
	return layout.Dims{Tree: m.treeBase(), Stats: min(m.width/4, statsMaxCols), Keys: keysRows}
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
