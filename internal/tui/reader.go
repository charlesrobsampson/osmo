package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/render"
)

// View is the screen for Bubble Tea: Render, plus the alternate screen setting.
func (m Model) View() tea.View {
	v := tea.NewView(m.Render())
	v.AltScreen = m.opts.AltScreen
	if m.opts.Mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.KeyboardEnhancements = KeyboardEnhancements()
	return v
}

// Render draws the reader in the middle of the screen and the status on the
// last rows. It always returns exactly height lines, none wider than width cells.
func (m Model) Render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	rows := m.paneRows()
	lines := make([]string, 0, m.height)
	if rows < m.height-m.statusRows() {
		lines = append(lines, m.title())
	}
	if m.sideCols() >= m.width {
		// A list on a screen too narrow for a column takes the whole screen.
		side, _ := m.sideLines(rows)
		lines = append(lines, side...)
	} else {
		panes := map[layout.Slot][]string{}
		placed := m.place(m.paused())
		for _, p := range placed {
			r := p.Rect
			if r.W <= 0 || r.H <= 0 {
				continue
			}
			switch p.Slot {
			case layout.SlotReader:
				panes[p.Slot] = m.waitingMark(m.reader(r.H, r.W), r.W)
			case layout.SlotTree:
				side, _ := m.sideLines(r.H)
				barRight := m.barRight(layout.SlotTree)
				for i, bar := range m.divider(layout.SlotTree, len(side)) {
					if barRight {
						side[i] += bar
					} else {
						side[i] = bar + side[i]
					}
				}
				panes[p.Slot] = side
			case layout.SlotStats:
				panes[p.Slot] = m.statsSlot(r.W, r.H)
			case layout.SlotKeys:
				panes[p.Slot] = m.keysHint(r.W, r.H)
			}
		}
		body := compose(placed, panes, rows)
		for _, p := range placed {
			if p.Slot == layout.SlotRule && p.Rect.H > 0 {
				body[p.Rect.Y] = m.rule(placed, p.Rect)
			}
		}
		lines = append(lines, body...)
	}
	lines = append(lines, m.status()...)
	return strings.Join(lines, "\n")
}

// sideLines is what the first feature with a side column draws in rows lines.
func (m Model) sideLines(rows int) ([]string, bool) {
	for _, f := range features {
		if f.side == nil {
			continue
		}
		if side, _, found := f.side(m, rows); found {
			return side, true
		}
	}
	return nil, false
}

// reader returns rows lines, width cells wide, with the word in the vertical middle.
func (m Model) reader(rows, width int) []string {
	for _, f := range features {
		if f.body == nil {
			continue
		}
		if lines, ok := f.body(m, rows, width); ok {
			return lines
		}
	}
	lines := aroundWord(rows, width, render.Pivot(m.word(), width, m.style()), m.style())
	// Two rows above the word row are the guide mark and the row above it: a
	// shorter pane has no room that the word does not need.
	if at := wordRow(rows) - 2; m.opts.SpeakerLabel && at >= 0 {
		st := ext[followState](m, followExt)
		if i := turnAt(st.turns, m.engine.Pos()); i >= 0 {
			label := "from: " + st.turns[i].Speaker
			if st.times[i] != "" && m.timesShown() {
				if withTime := label + " (" + st.times[i] + ")"; cellWidth(withTime) <= width {
					label = withTime
				}
			}
			lines[at] = centered(label, width)
		}
	}
	return lines
}

// aroundWord puts line on the word row, between the guide marks when there are
// rows for them.
func aroundWord(rows, width int, line string, s render.Style) []string {
	out := make([]string, max(rows, 0))
	switch {
	case rows <= 0:
	case rows < 3:
		out[wordRow(rows)] = line
	default:
		top, _, bottom := render.PivotLines("", width, s)
		at := wordRow(rows) - 1
		out[at], out[at+1], out[at+2] = top, line, bottom
	}
	return out
}

// style is the reader's colors, or none for the plain-text path.
func (m Model) style() render.Style {
	if m.opts.Color {
		return m.opts.Theme.readerStyle()
	}
	return render.Style{}
}

// word is the word to show: the one at the position, or the last at the end.
func (m Model) word() string {
	n := m.doc.WordCount()
	if n == 0 {
		return ""
	}
	w, _ := m.doc.Word(min(m.engine.Pos(), n-1))
	return w.Text
}

// status is the status rows: the section, the progress and the message from a
// feature or the prompt, which is blank when nothing needs it. A screen too short
// for the message row shows it in place of the progress, and one too short for the
// section row leaves the section out.
func (m Model) status() []string {
	pos := m.engine.Pos()
	heading := m.headingAt(pos)
	message := ""
	for _, f := range features {
		if f.status == nil {
			continue
		}
		h, line := f.status(m)
		if line != "" && message == "" {
			message = line
		}
		if h != "" {
			heading = h
		}
	}
	var section, progress string
	if !m.preset().QuietStatus {
		section = sectionRow(heading, m.width)
		left := m.left(pos)
		progress = progressRow(m.engine.Config().WPM, percent(pos, m.doc.WordCount()),
			left.Time-time.Duration(left.Blocks)*m.engine.Config().BlockEstimate, left.Blocks, m.width)
		if m.doc.Open() {
			// A percentage of a text that has no end yet would only mislead.
			fields := []string{fmt.Sprintf("%d wpm", m.engine.Config().WPM), fmt.Sprintf("%d words", m.doc.WordCount())}
			if rows, _ := m.readerSize(); m.playing && m.atHead && wordRow(rows)+2 >= rows {
				fields = append(fields, m.waitingGlyph())
			}
			progress = cond.Truncate(strings.Join(fields, sep), m.width, "")
		}
	}
	if m.opts.Color {
		quiet := fg(m.opts.Theme.Status)
		if section != "" {
			section = quiet.Render(section)
		}
		if progress != "" {
			progress = quiet.Render(progress)
		}
	}
	switch m.statusRows() {
	case 3:
		return []string{section, progress, message}
	case 2:
		if message != "" {
			progress = message
		}
		return []string{section, progress}
	}
	if message != "" {
		progress = message
	}
	return []string{progress}
}

// wordRow is the row the reader draws the word on, and so the row peek keeps it on.
func wordRow(rows int) int {
	if rows < 3 {
		return (rows - 1) / 2
	}
	return (rows-3)/2 + 1
}

// paneWidth is the width the reader gets.
func (m Model) paneWidth() int {
	for _, p := range m.place(true) {
		if p.Slot == layout.SlotReader {
			return p.Rect.W
		}
	}
	return m.width
}
