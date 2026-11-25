package tui

import (
	"strings"

	"github.com/charlesrobsampson/osmo/internal/render"
)

// Colors as SGR parameters, the form render.Style takes.
// The status line is drawn faint when color is on.
const (
	faint = "\x1b[2m"
	reset = "\x1b[0m"
)

var colorStyle = render.Style{Word: "", Pivot: "1;31", Guide: "2"}

// View draws the reader in the middle of the screen and the status line on the
// last row. It always returns exactly height lines, none wider than width cells.
func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	rows := m.height - 1 // the last row is the status line
	lines := make([]string, 0, m.height)
	lines = append(lines, m.reader(rows)...)
	lines = append(lines, m.status())
	return strings.Join(lines, "\n")
}

// reader returns rows lines with the word in the vertical middle.
func (m Model) reader(rows int) []string {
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
		out[(rows-1)/2] = render.Pivot(word, m.width, style)
		return out
	}
	top, mid, bottom := render.PivotLines(word, m.width, style)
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
	pos := m.engine.Pos()
	line := statusLine(m.headingAt(pos), m.engine.Config().WPM,
		percent(pos, m.doc.WordCount()), m.engine.Remaining(pos).Time, m.width)
	if m.opts.Color {
		return faint + line + reset
	}
	return line
}
