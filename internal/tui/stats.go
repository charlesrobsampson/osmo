package tui

import (
	"fmt"
	"sort"
	"strings"
)

// statsLines are the counts of the stats pane, one row each. They carry sizes
// and positions only, never the text.
func (m Model) statsLines() []string {
	pos, n := m.engine.Pos(), m.doc.WordCount()
	lines := []string{
		fmt.Sprintf("word  %d / %d", min(pos+1, n), n),
		fmt.Sprintf("read  %d%%", percent(pos, n)),
		fmt.Sprintf("speed %d wpm", m.engine.Config().WPM),
		fmt.Sprintf("left  %s", formatLeft(m.engine.Remaining(pos).Time)),
	}
	if h := m.doc.Headings; len(h) > 0 {
		at := sort.Search(len(h), func(i int) bool { return h[i].Pos > pos })
		lines = append(lines, fmt.Sprintf("part  %d / %d", at, len(h)))
	}
	return lines
}

// statsSlot draws the right-hand slot: a bar down its left edge, and the stats
// or, when the slot has tabs, the tab that is open under a header of the tabs.
func (m Model) statsSlot(width, rows int) []string {
	inner := width - barWidth
	var body []string
	if m.preset().Tabbed {
		var header strings.Builder
		for i, name := range slotTabs {
			if i == m.slotTab {
				name = "[" + name + "]"
			}
			header.WriteString(" " + name)
		}
		body = append(body, header.String())
		if m.slotTab == tabKeys {
			body = append(body, m.keysLines(inner, rows-1)...)
		} else {
			body = append(body, m.statsLines()...)
		}
	} else {
		body = m.statsLines()
	}
	out := make([]string, rows)
	for i := range out {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		out[i] = "|" + padCells(line, inner)
	}
	return out
}
