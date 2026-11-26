package tui

import (
	"github.com/charlesrobsampson/osmo/internal/doc"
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
	modes
)

// tickerContext is how many words the ticker shows each side of the current one.
const tickerContext = 3

// tickerRows is the ticker line on the reader's row.
func (m Model) tickerRows(rows, width int) []string {
	out := make([]string, rows)
	n := m.doc.WordCount()
	if n == 0 || rows <= 0 {
		return out
	}
	pos := m.peekWord()
	words := m.doc.Words
	texts := func(from, to int) []string {
		var out []string
		for _, w := range words[max(from, 0):min(to, n)] {
			out = append(out, w.Text)
		}
		return out
	}
	out[wordRow(rows)] = render.Ticker(texts(pos-tickerContext, pos), words[pos].Text,
		texts(pos+1, pos+1+tickerContext), width, m.style())
	return out
}

// scrollRows wraps the paragraphs around the current one, as many as there
// are rows so that enough lines are above and below, and draws them with the
// current line on the reader's row.
func (m Model) scrollRows(rows, width int) []string {
	if m.doc.WordCount() == 0 || rows <= 0 {
		return make([]string, max(rows, 0))
	}
	pos := m.peekWord()
	p, _ := m.doc.ParagraphOf(pos)
	first, _ := m.doc.Paragraph(max(p-rows, 0))
	last, _ := m.doc.Paragraph(min(p+rows, m.doc.ParagraphCount()-1))
	wrapped := wrapSpan(m.doc, doc.Span{Start: first.Start, End: last.End}, width)
	lines := make([]render.Line, len(wrapped))
	for i, l := range wrapped {
		lines[i].Cur = -1
		for w := l.start; w < l.end; w++ {
			lines[i].Words = append(lines[i].Words, m.doc.Words[w].Text)
			if w == pos {
				lines[i].Cur = w - l.start
			}
		}
	}
	return render.Scroll(lines, wordRow(rows), rows, width, m.style())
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
			}
			return nil, false
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Mode: func(m *Model) tea.Cmd {
				m.mode = (m.mode + 1) % modes
				return nil
			},
		}})
}
