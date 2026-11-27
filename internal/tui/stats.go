package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// statsLines are the rows of the stats pane. The percent counts words, so it
// is marked ~ while blocks are still ahead; the time of those blocks is not
// added to the words time but counted after it. The bars take the pane width,
// and the section rows only exist in a document with headings, after its first.
func (m Model) statsLines(width int) []string {
	pos, n := m.engine.Pos(), m.doc.WordCount()
	left := m.left(pos)
	approx := ""
	if left.Blocks > 0 {
		approx = "~"
	}
	lines := []string{
		fmt.Sprintf("word  %d / %d", min(pos+1, n), n),
		fmt.Sprintf("read  %s%d%%", approx, percent(pos, n)),
		fmt.Sprintf("speed %d wpm", m.engine.Config().WPM),
		"left  " + m.formatTimeLeft(left),
		progressBar(width, pos, n),
	}
	h := m.doc.Headings
	at := sort.Search(len(h), func(i int) bool { return h[i].Pos > pos })
	if at == 0 {
		return lines
	}
	start, end := h[at-1].Pos, n
	if at < len(h) {
		end = h[at].Pos
	}
	inSection := m.left(pos)
	afterSection := m.left(end)
	inSection.Time -= afterSection.Time
	inSection.Blocks -= afterSection.Blocks
	return append(lines,
		fmt.Sprintf("part  %d / %d", at, len(h)),
		h[at-1].Title,
		fmt.Sprintf("words %d / %d", min(pos+1, end)-start, end-start),
		"time  "+m.formatTimeLeft(inSection),
		progressBar(width, pos-start, end-start),
	)
}

// formatTimeLeft shows the time of the words, then the blocks counted apart.
func (m Model) formatTimeLeft(l timing.Left) string {
	return formatLeft(l.Time-time.Duration(l.Blocks)*m.engine.Config().BlockEstimate) + blockCount(l.Blocks)
}

// progressBar is plain ASCII so it needs no color and no wide glyphs.
func progressBar(width, done, total int) string {
	filled := 0
	if total > 0 {
		filled = min(max(done, 0), total) * width / total
	}
	return strings.Repeat("=", filled) + strings.Repeat("-", max(width-filled, 0))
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
			body = append(body, m.statsLines(inner)...)
		}
	} else {
		body = m.statsLines(inner)
	}
	out := m.divider(rows, false)
	barRight := m.barRight(layout.SlotStats)
	for i := range out {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		text := padCells(cond.Truncate(line, inner, ellipsis), inner)
		if barRight {
			out[i] = text + out[i]
		} else {
			out[i] += text
		}
	}
	return out
}
