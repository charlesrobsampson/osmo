package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/render"
)

// Colors as SGR parameters, the form render.Style takes.
var colorStyle = render.Style{Word: "", Pivot: "1;31", Guide: "2", Context: "2"}

// View is the screen for Bubble Tea: Render, plus the alternate screen setting.
func (m Model) View() tea.View {
	v := tea.NewView(m.Render())
	v.AltScreen = m.opts.AltScreen
	v.KeyboardEnhancements = keyboardEnhancements()
	return v
}

// Render draws the reader in the middle of the screen and the status line on the
// last row. It always returns exactly height lines, none wider than width cells.
func (m Model) Render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	rows := m.height - 1 // the last row is the status line
	lines := make([]string, 0, m.height)
	var side []string
	var cols int
	var found bool
	for _, f := range features {
		if f.side == nil {
			continue
		}
		if side, cols, found = f.side(m, rows); found {
			break
		}
	}
	// A hook that returns the screen's whole width has taken the screen: there
	// is no reader beside it.
	switch {
	case !found:
		lines = append(lines, m.reader(rows, m.width)...)
	case cols >= m.width:
		lines = append(lines, side...)
	default:
		body := m.reader(rows, m.paneWidth())
		for i := range body {
			lines = append(lines, side[i]+"|"+body[i])
		}
	}
	lines = append(lines, m.status())
	return strings.Join(lines, "\n")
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
	out := make([]string, rows)
	if rows <= 0 {
		return out
	}
	word := m.word()
	if rows < 3 {
		out[wordRow(rows)] = render.Pivot(word, width, m.style())
		return out
	}
	top, mid, bottom := render.PivotLines(word, width, m.style())
	at := wordRow(rows) - 1
	out[at], out[at+1], out[at+2] = top, mid, bottom
	return out
}

// style is the reader's colors, or none for the plain-text path.
func (m Model) style() render.Style {
	if m.opts.Color {
		return colorStyle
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

func (m Model) status() string {
	pos := m.engine.Pos()
	heading := m.headingAt(pos)
	for _, f := range features {
		if f.status == nil {
			continue
		}
		h, line := f.status(m)
		if line != "" {
			return line
		}
		if h != "" {
			heading = h
		}
	}
	line := statusLine(heading, m.engine.Config().WPM,
		percent(pos, m.doc.WordCount()), m.engine.Remaining(pos).Time, m.width)
	if m.opts.Color {
		return lipgloss.NewStyle().Faint(true).Render(line)
	}
	return line
}

// wordRow is the row the reader draws the word on, and so the row peek keeps it on.
func wordRow(rows int) int {
	if rows < 3 {
		return (rows - 1) / 2
	}
	return (rows-3)/2 + 1
}

// paneWidth is the width the reader gets: all of the screen, less the side column.
func (m Model) paneWidth() int {
	if cols := m.slotCols(); cols > 0 {
		return m.width - cols - 1
	}
	return m.width
}
