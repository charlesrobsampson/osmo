package tui

import (
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

// barWidth is the cell a side column keeps for the bar between it and the reader.
const barWidth = 1

// screenTree is the layout of the screen above the status row: the reader,
// with a side column of sideCols cells and its bar to the left when sideCols
// is above zero.
func screenTree(sideCols int) layout.Tree {
	return layout.Tree{Root: layout.Node{Axis: layout.Row, Children: []layout.Node{
		{Slot: layout.SlotTree, Size: layout.Size{Fixed: sideCols + barWidth}, Hidden: sideCols == 0},
		{Slot: layout.SlotReader},
	}}}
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
