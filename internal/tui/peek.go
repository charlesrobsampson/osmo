package tui

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/render"
)

type peekLevel int

const (
	peekSentence peekLevel = iota
	peekParagraph
	peekSection
)

// peekLine is a row of wrapped context: the words [start, end). An empty one
// is the blank row between paragraphs.
type peekLine struct{ start, end int }

// peek is the context view that takes the reader's place. It reads the
// reader's position and never changes it.
type peek struct {
	open  bool
	level peekLevel
	sent  int // sentence the view is on; h and l move it
	line  int // line of lines on the fixed row (paragraph and section)
	lines []peekLine
	width int // pane width the lines were wrapped for
	seen  int // reader position the view was last made for
}

var reverse = lipgloss.NewStyle().Reverse(true)

// peekWord is the reader's word, the last at the end.
func (m Model) peekWord() int { return min(m.engine.Pos(), m.doc.WordCount()-1) }

// openPeek pauses the reader and shows the sentence being read.
func (m *Model) openPeek() {
	if m.doc.WordCount() == 0 {
		return
	}
	m.stop()
	m.endHold()
	m.peek = peek{open: true}
	m.resetPeek()
}

// resetPeek puts the view on the reader's word at the current level.
func (m *Model) resetPeek() {
	pos := m.peekWord()
	m.peek.seen = m.engine.Pos()
	m.peek.sent, _ = m.doc.SentenceOf(pos)
	m.layoutPeek()
	m.peek.line = m.lineOf(pos)
}

// cyclePeek shows the next level. Without headings there is no section.
func (m *Model) cyclePeek() {
	m.peek.level = (m.peek.level + 1) % (peekSection + 1)
	if m.peek.level == peekSection && len(m.doc.Headings) == 0 {
		m.peek.level = peekSentence
	}
	m.resetPeek()
}

// peekSpan is the words the level shows, or false for a sentence, which is
// laid out around the pivot instead of wrapped.
func (m Model) peekSpan() (doc.Span, bool) {
	pos := m.peekWord()
	switch m.peek.level {
	case peekParagraph:
		p, _ := m.doc.ParagraphOf(pos)
		span, _ := m.doc.Paragraph(p)
		return span, true
	case peekSection:
		return m.sectionSpan(pos), true
	}
	return doc.Span{}, false
}

// sectionSpan is the words from the heading at or before pos to the next
// heading; before the first heading it starts at the first word.
func (m Model) sectionSpan(pos int) doc.Span {
	h := m.doc.Headings
	i := sort.Search(len(h), func(i int) bool { return h[i].Pos > pos })
	span := doc.Span{End: m.doc.WordCount()}
	if i > 0 {
		span.Start = h[i-1].Pos
	}
	if i < len(h) {
		span.End = h[i].Pos
	}
	return span
}

// layoutPeek wraps the span of the level to the pane.
func (m *Model) layoutPeek() {
	m.peek.width = m.paneWidth()
	m.peek.lines = nil
	if span, ok := m.peekSpan(); ok {
		m.peek.lines = wrapSpan(m.doc, span, m.peek.width)
	}
}

// wrapSpan wraps the words of span to width cells. Paragraphs are separated by
// a blank line. The width less two is used when there is room, a cell each side
// for the marker of a word at the edge.
func wrapSpan(d *doc.Document, span doc.Span, width int) []peekLine {
	if span.End <= span.Start {
		return nil
	}
	inner := width
	if width >= 3 {
		inner -= 2
	}
	var lines []peekLine
	first, _ := d.ParagraphOf(span.Start)
	last, _ := d.ParagraphOf(span.End - 1)
	for p := first; p <= last; p++ {
		para, _ := d.Paragraph(p)
		start, end := max(para.Start, span.Start), min(para.End, span.End)
		if p > first {
			lines = append(lines, peekLine{start, start})
		}
		used, from := 0, start
		for i := start; i < end; i++ {
			w := min(cellWidth(d.Words[i].Text), inner)
			if i > from && used+1+w > inner {
				lines = append(lines, peekLine{from, i})
				used, from = 0, i
			}
			if i > from {
				used++
			}
			used += w
		}
		if end > from {
			lines = append(lines, peekLine{from, end})
		}
	}
	return lines
}

// lineOf is the line holding word pos.
func (m Model) lineOf(pos int) int {
	l := m.peek.lines
	return min(sort.Search(len(l), func(i int) bool { return l[i].end > pos }), max(len(l)-1, 0))
}

// syncPeek follows the reader when something other than peek moved it, and
// the pane when its width changed.
func (m *Model) syncPeek() {
	if m.engine.Pos() != m.peek.seen {
		m.resetPeek()
	} else if m.paneWidth() != m.peek.width {
		// Rewrapping renumbers the lines, so find the scroll place again by
		// the word it was on: the reader's word if the view was on its line.
		at := m.peekWord()
		if len(m.peek.lines) > 0 {
			if l := m.peek.lines[m.peek.line]; at < l.start || at >= l.end {
				at = l.start
			}
		}
		m.layoutPeek()
		m.peek.line = m.lineOf(at)
	}
}

// peekKey handles a key while peek is open. handled is false for keys the
// reader should still see (quit, speed, jumps).
func (m Model) peekKey(name string) (Model, bool) {
	act := m.keymap[name]
	if name == "esc" {
		act = keys.PeekClose
	}
	switch act {
	case keys.Peek:
		m.cyclePeek()
	case keys.PeekClose, keys.PlayPause:
		m.peek = peek{}
	case keys.HoldForward:
		m.scrollPeek(max(m.matcher.Typed(), 1))
	case keys.HoldBack:
		m.scrollPeek(-max(m.matcher.Typed(), 1))
	case keys.SentenceNext:
		for range max(m.matcher.Typed(), 1) {
			if !m.stepPeekSentence(1) {
				break
			}
		}
	case keys.SentencePrev:
		for range max(m.matcher.Typed(), 1) {
			if !m.stepPeekSentence(-1) {
				break
			}
		}
	default:
		return m, false
	}
	return m, true
}

// scrollPeek moves the wrapped view by lines, stopping at the first and last.
func (m *Model) scrollPeek(delta int) {
	if m.peek.level == peekSentence || len(m.peek.lines) == 0 {
		return
	}
	m.peek.line = clamp(m.peek.line+delta, 0, len(m.peek.lines)-1)
	if l := m.peek.lines[m.peek.line]; l.end > l.start {
		m.peek.sent = m.doc.Words[l.start].Sentence
	}
}

// stepPeekSentence moves to the previous or next sentence and says whether it
// moved. A sentence is
// shown whole; in a paragraph or section the view scrolls to it, and stops at
// the edges of the span.
func (m *Model) stepPeekSentence(delta int) bool {
	target, ok := m.doc.Sentence(m.peek.sent + delta)
	if !ok {
		return false
	}
	if span, wrapped := m.peekSpan(); wrapped {
		if target.Start < span.Start || target.Start >= span.End {
			return false
		}
		m.peek.line = m.lineOf(target.Start)
	}
	m.peek.sent += delta
	return true
}

// peekRows draws peek in place of the word, with the word on the reader's row.
func (m Model) peekRows(rows, width int) []string {
	out := make([]string, rows)
	if rows <= 0 {
		return out
	}
	at := wordRow(rows)
	cur := m.peekWord()
	if m.peek.level == peekSentence {
		out[at] = m.peekSentenceRow(cur, width)
		return out
	}
	for r := range out {
		if i := m.peek.line + r - at; i >= 0 && i < len(m.peek.lines) {
			out[r] = m.peekWrappedRow(m.peek.lines[i], cur, width)
		}
	}
	return out
}

// peekSentenceRow lays the sentence out around the pivot column like the
// reader does, so the word does not move when peek opens. The marker takes the
// place of the spaces next to the word, so nothing else moves either.
func (m Model) peekSentenceRow(cur, width int) string {
	span, _ := m.doc.Sentence(m.peek.sent)
	anchor, marked := span.Start, cur >= span.Start && cur < span.End
	if marked {
		anchor = cur
	}
	words := m.doc.Words
	join := func(from, to int) string {
		parts := make([]string, 0, to-from)
		for _, w := range words[from:to] {
			parts = append(parts, w.Text)
		}
		return strings.Join(parts, " ")
	}
	before, after := join(span.Start, anchor), join(anchor+1, span.End)
	head, pivot, tail := render.Split(words[anchor].Text)
	left, right := before, pivot+tail
	switch {
	case marked && !m.opts.Color:
		left, right = before+"["+head, pivot+tail+"]"+after
	default:
		if before != "" {
			left += " "
		}
		left += head
		if after != "" {
			right += " " + after
		}
	}

	col := render.PivotColumn(width)
	if over := cellWidth(left) - col; over > 0 {
		left = cond.TruncateLeft(left, over+cellWidth(ellipsis), ellipsis)
	}
	right = cond.Truncate(right, width-col, ellipsis)
	pad := strings.Repeat(" ", col-cellWidth(left))
	if marked && m.opts.Color {
		lead := cond.Truncate(left, max(cellWidth(left)-cellWidth(head), 0), "")
		hit := cond.Truncate(right, cellWidth(pivot+tail), "")
		return pad + lead + reverse.Render(left[len(lead):]+hit) + right[len(hit):] +
			strings.Repeat(" ", width-col-cellWidth(right))
	}
	return pad + left + right + strings.Repeat(" ", width-col-cellWidth(right))
}

// peekWrappedRow draws one wrapped line, the word marked if it is on it. The
// marker takes the place of the spaces around the word, or of the cell kept
// free at either edge.
func (m Model) peekWrappedRow(l peekLine, cur, width int) string {
	if l.end == l.start {
		return ""
	}
	inner, edge := width, width >= 3
	if edge {
		inner -= 2
	}
	var b strings.Builder
	mark := !m.opts.Color && edge
	sep := func(i int, atWord bool) string {
		switch {
		case !mark || !atWord:
			return " "
		case i == cur:
			return "["
		}
		return "]"
	}
	if edge {
		b.WriteString(sep(cur, l.start == cur))
	}
	for i := l.start; i < l.end; i++ {
		if i > l.start {
			b.WriteString(sep(i, i == cur || i == cur+1))
		}
		text := cond.Truncate(m.doc.Words[i].Text, inner, ellipsis)
		if i == cur && m.opts.Color {
			text = reverse.Render(text)
		}
		b.WriteString(text)
	}
	if edge {
		b.WriteString(sep(cur+1, l.end-1 == cur))
	}
	return b.String()
}

func init() {
	register(feature{name: "peek",
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if !m.peek.open {
				return m, nil, false
			}
			next, ok := m.peekKey(keyName(msg))
			return next, nil, ok
		},
		modal: func(m Model) bool { return m.peek.open },
		body: func(m Model, rows, width int) ([]string, bool) {
			if !m.peek.open {
				return nil, false
			}
			return m.peekRows(rows, width), true
		},
		sync: func(m Model) Model {
			if m.peek.open {
				m.syncPeek()
			}
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Peek: func(m *Model) tea.Cmd {
				m.openPeek()
				return nil
			},
			keys.PeekClose: func(*Model) tea.Cmd { return nil }, // peekKey closes it while open
		}})
}
