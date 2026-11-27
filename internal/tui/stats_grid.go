package tui

import (
	"slices"
	"strings"
)

const (
	// statsGridMinCols is the narrowest pane, bar excluded, that lays facts
	// side by side: two columns of the column form.
	statsGridMinCols = 2 * (statsMaxCols - barWidth)

	// statsGap is the cells between facts on a row.
	statsGap = 2
)

// statsGridLines lay the facts of the reading and the section out in rows
// across the pane. Each fact keeps the width of its longest text so values
// changing do not shake their neighbours. With room for them each group is
// followed by its bar; with too few rows the bars share one row, then the
// section goes, then the bars, so the reading facts are the last to go.
func (m Model) statsGridLines(width, rows int) []string {
	f := m.statsFacts()
	reading := flowFacts(f.reading, width)
	readBar := []string{progressBar(width, f.readDone, f.readTotal)}
	choices := [][]string{slices.Concat(reading, readBar), reading}
	if f.section != nil {
		section := flowFacts(f.section, width)
		half := (width - statsGap) / 2
		shared := []string{progressBar(half, f.readDone, f.readTotal) + strings.Repeat(" ", statsGap) +
			progressBar(width-half-statsGap, f.sectionDone, f.sectionOf)}
		choices = slices.Concat([][]string{
			slices.Concat(reading, readBar, section, []string{progressBar(width, f.sectionDone, f.sectionOf)}),
			slices.Concat(reading, section, shared),
			slices.Concat(reading, section),
		}, choices)
	}
	for _, c := range choices {
		if len(c) <= rows {
			return c
		}
	}
	return reading
}

// flowFacts puts the facts in rows of width cells, left to right, a fact on
// the next row when it does not fit. A fact wider than the pane is cut.
func flowFacts(facts []statFact, width int) []string {
	var rows []string
	row, used := "", 0
	for _, f := range facts {
		cell := min(max(cellWidth(f.text), cellWidth(f.widest)), width)
		if used > 0 && used+statsGap+cell > width {
			rows = append(rows, row)
			row, used = "", 0
		}
		if used > 0 {
			row += strings.Repeat(" ", statsGap)
			used += statsGap
		}
		row += padCells(f.text, cell)
		used += cell
	}
	return append(rows, row)
}
