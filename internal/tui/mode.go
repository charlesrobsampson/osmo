package tui

import (
	"fmt"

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
	for _, w := range m.doc.Words[max(from, 0):min(to, m.doc.WordCount())] {
		out = append(out, w.Text)
	}
	return out
}

// tickerRows is the ticker line on the reader's row, with pivot mode's guide above and below it.
func (m Model) tickerRows(rows, width int) []string {
	if m.doc.WordCount() == 0 || rows <= 0 {
		return make([]string, max(rows, 0))
	}
	pos := m.peekWord()
	line := render.Ticker(m.wordTexts(pos-modeContext, pos), m.doc.Words[pos].Text,
		m.wordTexts(pos+1, pos+1+modeContext), width, m.style())
	return aroundWord(rows, width, line, m.style())
}

// scrollRows is the words around the current one a row each, with the
// current word on the reader's row.
func (m Model) scrollRows(rows, width int) []string {
	if m.doc.WordCount() == 0 || rows <= 0 {
		return make([]string, max(rows, 0))
	}
	pos := m.peekWord()
	return render.Scroll(m.wordTexts(pos-modeContext, pos), m.doc.Words[pos].Text,
		m.wordTexts(pos+1, pos+1+modeContext), wordRow(rows), rows, width, m.style())
}

// pageRows wraps the paragraphs around the current one, as many as there are
// rows so that enough lines are above and below, and draws them with the
// current line on the reader's row.
func (m Model) pageRows(rows, width int) []string {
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
	return render.Page(lines, wordRow(rows), rows, width, m.style())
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
