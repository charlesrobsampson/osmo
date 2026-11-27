package tui

import "github.com/charlesrobsampson/osmo/internal/layout"

// glyphs are the cells of one divider: the body and its two ends. They are
// drawn as a set so a line never has a gap. faintBody dims the body so the
// marked ends and a focused line stand out.
type glyphs struct {
	body, top, bottom string
	faintBody         bool
}

var (
	boxLight  = glyphs{"│", "╷", "╵", true}
	boxHeavy  = glyphs{"┃", "╻", "╹", false}
	boxCaps   = glyphs{"│", "╻", "╹", true}
	plainLine = glyphs{"|", "|", "|", false}
	plainBold = glyphs{"|", "#", "#", false}
)

// sideHasKeys is whether the tree column, or the list that takes its place,
// holds the keys rather than the reader.
func (m Model) sideHasKeys() bool {
	return m.treeShown() || m.search.open || m.marks.open
}

// divider draws the bar cell of each of rows rows of the side column slot. The
// tree's bar is heavy all the way down while the side column has the keys;
// while the reader has them every bar keeps a light body and gets heavy ends.
// A bar that ends against a rule runs straight to it, because the rule draws
// the junction. Box glyphs go with color. The plain-text path keeps | for the
// body and marks the tree's ends with # when it has the keys.
func (m Model) divider(slot layout.Slot, rows int) []string {
	var g glyphs
	side, treeEdge := m.sideHasKeys(), slot == layout.SlotTree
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
	var pane layout.Rect
	placed := m.place(m.paused())
	for _, p := range placed {
		if p.Slot == slot {
			pane = p.Rect
		}
	}
	ruleAbove, ruleBelow := false, false
	for _, p := range placed {
		if p.Slot == layout.SlotRule && p.Rect.H > 0 {
			ruleAbove = ruleAbove || p.Rect.Y+p.Rect.H == pane.Y
			ruleBelow = ruleBelow || p.Rect.Y == pane.Y+pane.H
		}
	}
	out := make([]string, rows)
	for i := range out {
		out[i] = g.body
		faint := g.faintBody
		switch {
		case i == 0 && ruleAbove, i == rows-1 && ruleBelow:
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
