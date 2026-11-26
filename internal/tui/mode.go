package tui

import (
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

// tickerRows is the ticker line on the reader's row.
func (m Model) tickerRows(rows, width int) []string {
	out := make([]string, rows)
	if m.doc.WordCount() == 0 || rows <= 0 {
		return out
	}
	pos := m.peekWord()
	out[wordRow(rows)] = render.Ticker(m.wordTexts(pos-modeContext, pos), m.doc.Words[pos].Text,
		m.wordTexts(pos+1, pos+1+modeContext), width, m.style())
	return out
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
