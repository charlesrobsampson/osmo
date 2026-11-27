package tui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// statFact is one fact of the stats pane. widest is the longest text it will
// take, so a pane that lays facts side by side can keep their cells still.
type statFact struct{ text, widest string }

// statsFacts are the facts of the stats pane. The percent counts words, so it
// is marked ~ while blocks are still ahead; the time of those blocks is not
// added to the words time but counted after it. The section facts only exist
// in a document with headings, after its first.
type statsFacts struct {
	reading, section       []statFact
	readDone, readTotal    int
	sectionDone, sectionOf int
}

func (m Model) statsFacts() statsFacts {
	pos, n := m.engine.Pos(), m.doc.WordCount()
	left := m.left(pos)
	approx := ""
	if left.Blocks > 0 {
		approx = "~"
	}
	f := statsFacts{
		reading: []statFact{
			{fmt.Sprintf("word  %d / %d", min(pos+1, n), n), fmt.Sprintf("word  %d / %d", n, n)},
			{fmt.Sprintf("read  %s%d%%", approx, percent(pos, n)), "read  ~100%"},
			{fmt.Sprintf("speed %d wpm", m.engine.Config().WPM), "speed 1000 wpm"},
			{"left  " + m.formatTimeLeft(left), "left  " + m.formatTimeLeft(m.left(0))},
		},
		readDone: pos, readTotal: n,
	}
	h := m.doc.Headings
	at := sort.Search(len(h), func(i int) bool { return h[i].Pos > pos })
	if at == 0 {
		return f
	}
	start, end := h[at-1].Pos, n
	if at < len(h) {
		end = h[at].Pos
	}
	afterSection := m.left(end)
	inSection := func(from int) timing.Left {
		l := m.left(from)
		l.Time -= afterSection.Time
		l.Blocks -= afterSection.Blocks
		return l
	}
	f.section = []statFact{
		{fmt.Sprintf("part  %d / %d", at, len(h)), fmt.Sprintf("part  %d / %d", len(h), len(h))},
		{h[at-1].Title, h[at-1].Title},
		{fmt.Sprintf("words %d / %d", min(pos+1, end)-start, end-start), fmt.Sprintf("words %d / %d", end-start, end-start)},
		{"time  " + m.formatTimeLeft(inSection(pos)), "time  " + m.formatTimeLeft(inSection(start))},
	}
	f.sectionDone, f.sectionOf = pos-start, end-start
	return f
}

// statsLines are the rows of the stats pane in a column: a fact to a line and
// the bars across the pane width.
func (m Model) statsLines(width int) []string {
	f := m.statsFacts()
	lines := make([]string, 0, len(f.reading)+len(f.section)+2)
	for _, fact := range f.reading {
		lines = append(lines, fact.text)
	}
	lines = append(lines, progressBar(width, f.readDone, f.readTotal))
	if f.section == nil {
		return lines
	}
	for _, fact := range f.section {
		lines = append(lines, fact.text)
	}
	return append(lines, progressBar(width, f.sectionDone, f.sectionOf))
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

// statsBody is the facts in the form that suits the pane: across it when it is
// wide, a column when it is not.
func (m Model) statsBody(width, rows int) []string {
	if width >= statsGridMinCols {
		return m.statsGridLines(width, rows)
	}
	return m.statsLines(width)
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
		body = append(body, header.String()+"  "+m.layoutName())
		if m.slotTab == tabKeys {
			body = append(body, m.keysLines(inner, rows-1)...)
		} else {
			body = append(body, m.statsBody(inner, rows-1)...)
		}
	} else {
		body = m.statsBody(inner, rows)
	}
	out := m.divider(layout.SlotStats, rows)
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
