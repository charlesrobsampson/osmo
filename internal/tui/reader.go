package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/render"
)

// Colors as SGR parameters, the form render.Style takes.
var colorStyle = render.Style{Word: "", Pivot: "1;31", Guide: "2"}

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
	if m.search.prompting && m.slotCols() == 0 {
		lines = append(lines, m.search.results.View(m.width, rows, m.opts.Color)...)
	} else if cols := m.slotCols(); cols > 0 {
		pane := m.tree
		if m.search.open {
			pane = m.search.results
		}
		paneLines := pane.View(cols, rows, m.opts.Color)
		body := m.reader(rows, m.width-cols-1)
		for i := range body {
			lines = append(lines, paneLines[i]+"|"+body[i])
		}
	} else {
		lines = append(lines, m.reader(rows, m.width)...)
	}
	lines = append(lines, m.status())
	return strings.Join(lines, "\n")
}

// reader returns rows lines, width cells wide, with the word in the vertical middle.
func (m Model) reader(rows, width int) []string {
	out := make([]string, rows)
	if rows <= 0 {
		return out
	}
	style := render.Style{}
	if m.opts.Color {
		style = colorStyle
	}
	word := m.word()
	if rows < 3 {
		out[(rows-1)/2] = render.Pivot(word, width, style)
		return out
	}
	top, mid, bottom := render.PivotLines(word, width, style)
	at := (rows - 3) / 2
	out[at], out[at+1], out[at+2] = top, mid, bottom
	return out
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
	if m.search.prompting {
		return m.searchLine()
	}
	pos := m.engine.Pos()
	heading := m.headingAt(pos)
	if m.search.query != "" {
		heading = m.searchLabel()
	}
	line := statusLine(heading, m.engine.Config().WPM,
		percent(pos, m.doc.WordCount()), m.engine.Remaining(pos).Time, m.width)
	if m.opts.Color {
		return lipgloss.NewStyle().Faint(true).Render(line)
	}
	return line
}
