package tui

import "github.com/charlesrobsampson/osmo/internal/layout"

// glyphs are the cells of one divider: the body, its two ends, and the end
// that meets the keys row. They are drawn as a set so a line never has a gap.
// faintBody dims the body so the marked ends and a focused line stand out.
type glyphs struct {
	body, top, bottom, join, joinTop string
	faintBody                        bool
}

var (
	boxLight  = glyphs{"│", "╷", "╵", "┴", "┬", true}
	boxHeavy  = glyphs{"┃", "╻", "╹", "┻", "┳", false}
	boxCaps   = glyphs{"│", "╻", "╹", "┻", "┳", true}
	plainLine = glyphs{"|", "|", "|", "+", "+", false}
	plainBold = glyphs{"|", "#", "#", "#", "#", false}
)

// divider draws the bar cell of each of rows rows of a side column. The tree's
// bar (treeEdge) is heavy all the way down while the side column has the keys;
// while the reader has them every bar keeps a light body and gets heavy ends.
// Box glyphs go with color. The plain-text path keeps | for the body, marks
// the tree's ends with # when it has the keys, and joins the keys row with +.
func (m Model) divider(rows int, treeEdge bool) []string {
	var g glyphs
	side := m.treeShown() || m.search.open || m.marks.open
	switch {
	case m.opts.Color && side && treeEdge:
		g = boxHeavy
	case m.opts.Color && !side:
		g = boxCaps
	case m.opts.Color:
		g = boxLight
	case side && treeEdge:
		g = plainBold
	default:
		g = plainLine
	}
	// The bar joins the keys row only when it ends against it.
	keysBelow, keysAbove := false, false
	var tree, keys layout.Rect
	for _, p := range m.place(m.paused()) {
		switch p.Slot {
		case layout.SlotTree:
			tree = p.Rect
		case layout.SlotKeys:
			keys = p.Rect
		}
	}
	if keys.W > 0 && keys.H > 0 {
		keysAbove = keys.Y+keys.H == tree.Y || tree.H == 0 && keys.Y == 0
		keysBelow = keys.Y == tree.Y+tree.H || tree.H == 0 && !keysAbove
	}
	out := make([]string, rows)
	for i := range out {
		out[i] = g.body
		faint := g.faintBody
		switch {
		case i == 0 && keysAbove:
			out[i], faint = g.joinTop, false
		case i == rows-1 && keysBelow:
			out[i], faint = g.join, false
		case i == rows-1 && rows > 1:
			out[i], faint = g.bottom, false
		case i == 0 && rows > 1:
			out[i], faint = g.top, false
		}
		if m.opts.Color {
			style := fg(m.opts.Theme.Frame).Faint(faint)
			out[i] = style.Render(out[i])
		}
	}
	return out
}
