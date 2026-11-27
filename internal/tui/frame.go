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
	keysBelow, keysAbove := false, false
	for _, p := range m.place(m.paused()) {
		if p.Slot == layout.SlotKeys && p.Rect.W > 0 && p.Rect.H > 0 {
			keysAbove = p.Rect.Y == 0
			keysBelow = !keysAbove
		}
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
