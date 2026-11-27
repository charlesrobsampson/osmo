package tui

import "github.com/charlesrobsampson/osmo/internal/layout"

// glyphs are the cells of one divider: the body, its two ends, and the end
// that meets the keys row. They are drawn as a set so a line never has a gap.
type glyphs struct{ body, top, bottom, join string }

var (
	boxLight  = glyphs{"│", "╷", "╵", "┴"}
	boxHeavy  = glyphs{"┃", "╻", "╹", "┻"}
	boxCaps   = glyphs{"│", "╻", "╹", "┻"}
	plainLine = glyphs{"|", "|", "|", "+"}
	plainBold = glyphs{"|", "#", "#", "#"}
)

// sideFocused is whether the keys are in the side column rather than the reader.
func (m Model) sideFocused() bool {
	return m.treeShown() || m.search.open || m.marks.open
}

// divider draws the bar cell of each of rows rows of a side column. The tree's
// bar (treeEdge) is heavy all the way down while the side column has the keys;
// while the reader has them every bar keeps a light body and gets heavy ends.
// Box glyphs go with color. The plain-text path keeps | for the body, marks
// the tree's ends with # when it has the keys, and joins the keys row with +.
func (m Model) divider(rows int, treeEdge bool) []string {
	var g glyphs
	side := m.sideFocused()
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
	keysBelow := false
	for _, p := range m.place(m.paused()) {
		keysBelow = keysBelow || p.Slot == layout.SlotKeys && p.Rect.W > 0 && p.Rect.H > 0
	}
	out := make([]string, rows)
	for i := range out {
		out[i] = g.body
		switch {
		case i == rows-1 && keysBelow:
			out[i] = g.join
		case i == rows-1 && rows > 1:
			out[i] = g.bottom
		case i == 0 && rows > 1:
			out[i] = g.top
		}
		if m.opts.Color {
			style := fg(m.opts.Theme.Frame).Faint(out[i] == "│")
			out[i] = style.Render(out[i])
		}
	}
	return out
}
