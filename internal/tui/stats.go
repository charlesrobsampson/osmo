package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// statsLines are the rows of the stats pane. The percent counts words, so it
// is marked ~ while blocks are still ahead; the time of those blocks is not
// added to the words time but counted after it.
func (m Model) statsLines() []string {
	pos, n := m.engine.Pos(), m.doc.WordCount()
	left := m.engine.Remaining(pos)
	approx := ""
	if left.Blocks > 0 {
		approx = "~"
	}
	words := left.Time - time.Duration(left.Blocks)*m.engine.Config().BlockEstimate
	timeLeft := formatLeft(words)
	switch left.Blocks {
	case 0:
	case 1:
		timeLeft += " + 1 block"
	default:
		timeLeft += fmt.Sprintf(" + %d blocks", left.Blocks)
	}
	lines := []string{
		fmt.Sprintf("word  %d / %d", min(pos+1, n), n),
		fmt.Sprintf("read  %s%d%%", approx, percent(pos, n)),
		fmt.Sprintf("speed %d wpm", m.engine.Config().WPM),
		"left  " + timeLeft,
	}
	if h := m.doc.Headings; len(h) > 0 {
		at := sort.Search(len(h), func(i int) bool { return h[i].Pos > pos })
		lines = append(lines, fmt.Sprintf("part  %d / %d", at, len(h)))
		if title := m.headingAt(pos); title != "" {
			lines = append(lines, title)
		}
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
		out[i] = "|" + padCells(cond.Truncate(line, inner, ellipsis), inner)
	}
	return out
}
