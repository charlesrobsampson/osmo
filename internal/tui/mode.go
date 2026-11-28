package tui

import (
	"fmt"
	"sort"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/render"

	tea "charm.land/bubbletea/v2"
)

// readMode is how the reader draws the word. Modes only draw: the position is
// the engine's, so changing mode keeps the place.
type readMode int

const (
	modePivot readMode = iota
	modeTicker
	modeScroll
	modePage
	modes
)

var modeNames = [modes]string{"pivot", "ticker", "scroll", "page"}

const modeNoteExt = "mode-note"

// modeContext is how many words the ticker and scroll show each side of the current one.
const modeContext = 3

// wordTexts is the text of the words from..to, cut to the document.
func (m Model) wordTexts(from, to int) []string {
	var out []string
	for i := max(from, 0); i < min(to, m.doc.WordCount()); i++ {
		out = append(out, m.doc.WordText(i))
	}
	return out
}

// tickerRows is the ticker line on the reader's row, with pivot mode's guide above and below it.
func (m Model) tickerRows(rows, width int) []string {
	if m.doc.WordCount() == 0 || rows <= 0 {
		return make([]string, max(rows, 0))
	}
	pos := m.peekWord()
	line := render.Ticker(m.wordTexts(pos-modeContext, pos), m.doc.WordText(pos),
		m.wordTexts(pos+1, pos+1+modeContext), width, m.style())
	return aroundWord(rows, width, line, m.style())
}

// blocksAt is the blocks that sit before the word at pos and are drawn in the
// text, in order; a kind set to skip is not drawn.
func (m Model) blocksAt(pos int) []doc.Block {
	modes := ext[blockState](m, blockExt).modes
	n := m.doc.BlockCount()
	var out []doc.Block
	i := sort.Search(n, func(i int) bool { b, _ := m.doc.Block(i); return b.Pos >= pos })
	for ; i < n; i++ {
		if b, _ := m.doc.Block(i); b.Pos != pos {
			break
		} else if modes[b.Kind] != BlockSkip {
			out = append(out, b)
		}
	}
	return out
}

// blockRowsAt is the rows of the blocks before the word at pos, one after the
// other with a blank row between them. Each block gets at most a pane less two
// rows, so it fits the pane with the row that says it is cut.
func (m Model) blockRowsAt(pos, rows, width int) []string {
	var out []string
	for _, b := range m.blocksAt(pos) {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, m.inlineBlock(b, max(rows-2, 1), width)...)
	}
	return out
}

// rowBelowBlocks is the row the current word goes on: the reader's row, or lower
// when the blocks before it, and gap blank rows, do not fit above it, so the block
// the reader stopped at is whole; at the end of the text, higher when blocks come after the last word. The rows left are shared between the text
// before the block and what follows the word.
func (m Model) rowBelowBlocks(pos, rows, width, gap int) int {
	row := wordRow(rows)
	if end := m.doc.WordCount(); m.engine.Pos() >= end {
		// blocks after the last word are below it: leave them room
		if below := len(m.blockRowsAt(end, rows, width)); below > 0 {
			row = min(row, max(rows-1-below-gap, 0))
		}
		return row
	}
	if above := len(m.blockRowsAt(pos, rows, width)); above > 0 && above+gap > row {
		row = min(above+gap+max(rows-above-gap-1, 0)/2, rows-1)
	}
	return row
}

// scrollRows is the words around the current one a row each, with the
// current word on the reader's row and the blocks drawn between the words.
func (m Model) scrollRows(rows, width int) []string {
	if m.doc.WordCount() == 0 || rows <= 0 {
		return make([]string, max(rows, 0))
	}
	pos := m.peekWord()
	context := render.Style{Word: m.style().Context, Pivot: m.style().Context}
	var before, after []string
	for i := max(pos-modeContext, 0); i <= min(pos+modeContext, m.doc.WordCount()); i++ {
		rowsAt := m.blockRowsAt(i, rows, width)
		if i < m.doc.WordCount() && i != pos {
			rowsAt = append(rowsAt, render.Pivot(m.doc.WordText(i), width, context))
		}
		if i <= pos {
			before = append(before, rowsAt...)
		} else {
			after = append(after, rowsAt...)
		}
	}
	row := m.rowBelowBlocks(pos, rows, width, 0)
	return render.ScrollRows(before, m.doc.WordText(pos), after, row, rows, width, m.style())
}

// pageRows wraps the paragraphs around the current one, as many as there are
// rows so that enough lines are above and below, and draws them with the
// current line on the reader's row and the blocks between the paragraphs.
func (m Model) pageRows(rows, width int) []string {
	if m.doc.WordCount() == 0 || rows <= 0 {
		return make([]string, max(rows, 0))
	}
	pos := m.peekWord()
	p, _ := m.doc.ParagraphOf(pos)
	first, _ := m.doc.Paragraph(max(p-rows, 0))
	last, _ := m.doc.Paragraph(min(p+rows, m.doc.ParagraphCount()-1))
	wrapped := wrapSpan(m.doc, doc.Span{Start: first.Start, End: last.End}, width)
	var lines []render.Line
	blocksFor := func(at int) []render.Line {
		var out []render.Line
		for _, row := range m.blockRowsAt(at, rows, width) {
			out = append(out, render.Line{Cur: -1, Row: row})
		}
		if len(out) > 0 {
			out = append(out, render.Line{Cur: -1})
		}
		return out
	}
	lines = append(lines, blocksFor(first.Start)...)
	for _, l := range wrapped {
		if l.start == l.end { // the blank row before a paragraph, which blocks sit after
			lines = append(lines, render.Line{Cur: -1})
			lines = append(lines, blocksFor(l.start)...)
			continue
		}
		line := render.Line{Cur: -1}
		for w := l.start; w < l.end; w++ {
			line.Words = append(line.Words, m.doc.WordText(w))
			if w == pos {
				line.Cur = w - l.start
			}
		}
		lines = append(lines, line)
	}
	if last.End == m.doc.WordCount() {
		if tail := blocksFor(last.End); len(tail) > 0 {
			lines = append(append(lines, render.Line{Cur: -1}), tail...)
		}
	}
	row := m.rowBelowBlocks(pos, rows, width, 1)
	return render.Page(lines, row, rows, width, m.style())
}

func stepMode(by readMode) func(*Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		m.mode = (m.mode + by) % modes
		setExt(m, modeNoteExt, fmt.Sprintf("mode: %s", modeNames[m.mode]))
		return nil
	}
}

func init() {
	register(feature{name: "mode",
		body: func(m Model, rows, width int) ([]string, bool) {
			// peek takes the reader's place whatever the mode
			if m.peek.open {
				return nil, false
			}
			switch m.mode {
			case modeTicker:
				return m.tickerRows(rows, width), true
			case modeScroll:
				return m.scrollRows(rows, width), true
			case modePage:
				return m.pageRows(rows, width), true
			}
			return nil, false
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Mode:     stepMode(1),
			keys.ModeBack: stepMode(modes - 1),
		},
		key: func(m Model, _ tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if ext[string](m, modeNoteExt) != "" {
				setExt(&m, modeNoteExt, "")
			}
			return m, nil, false
		},
		status: func(m Model) (string, string) {
			return "", cond.Truncate(ext[string](m, modeNoteExt), m.width, ellipsis)
		}})
}
