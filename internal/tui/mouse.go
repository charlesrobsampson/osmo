package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/keys/hold"
	"github.com/charlesrobsampson/osmo/internal/layout"
)

// mouse handles a click or a wheel notch. Clicks of other buttons, releases and
// motion do nothing.
func (m Model) mouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	for _, f := range features {
		// The tree is meant to be clicked while it has the keys.
		if f.name != "tree" && f.modal != nil && f.modal(m) {
			return m, nil
		}
	}
	at := msg.Mouse()
	slot, r, ok := m.paneAt(at.X, at.Y)
	if !ok {
		return m, nil
	}
	inTree := slot == layout.SlotTree && m.treeOpen && !m.search.open

	switch msg.(type) {
	case tea.MouseClickMsg:
		if at.Button != tea.MouseLeft {
			return m, nil
		}
		switch {
		case inTree:
			// Row 0 of the pane is its title, and the last column the bar.
			row := m.tree.top + r.Y - 1
			onList := r.X < r.W-barWidth
			if !m.barRight(layout.SlotTree) {
				onList = r.X >= barWidth
			}
			if r.Y >= 1 && onList && row < m.tree.Len() {
				m.tree = m.tree.Select(row)
				m.openTreeItem()
			}
		case slot == layout.SlotReader && m.opts.ClickPlay:
			return m.act(keys.PlayPause)
		}
	case tea.MouseWheelMsg:
		delta := 0
		switch at.Button {
		case tea.MouseWheelUp:
			delta = -1
		case tea.MouseWheelDown:
			delta = 1
		}
		switch {
		case delta == 0:
		case inTree:
			m.tree = m.tree.Move(delta)
		case slot == layout.SlotReader:
			m.endHold()
			dir := hold.Forward
			if delta < 0 {
				dir = hold.Back
			}
			m.stepWord(dir)
		}
	}
	return m, nil
}

// paneAt is the pane drawn at a screen cell and the cell's place in that
// pane's rectangle, as r.X and r.Y with r.W and r.H the pane's size. It uses
// the layout Render draws with, so a click lands on what the user sees.
func (m Model) paneAt(x, y int) (slot layout.Slot, at layout.Rect, ok bool) {
	if m.sideCols() >= m.width {
		return slot, at, false // a list owns the whole screen
	}
	y -= m.height - m.statusRows() - m.paneRows() // the title row
	for _, p := range m.place(m.paused()) {
		r := p.Rect
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return p.Slot, layout.Rect{X: x - r.X, Y: y - r.Y, W: r.W, H: r.H}, true
		}
	}
	return slot, at, false
}
