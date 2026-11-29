package reader

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// NewGrowing makes a reader over a document that is written while it is read, as
// when an agent speaks a turn. It starts empty and open. The host adds words
// with Append, or with an AppendMsg from a command, starts a section with
// Section or SectionMsg, and ends the turn with Close or CloseMsg.
//
// The reader shows the words that exist. At the last one it waits and shows a
// marker, goes on at the same pace when more come, and never skips or rewinds:
// if words come faster than it reads, it lags behind them, and the go-to-end key
// catches up. After Close it ends at the last word like any document. Nothing is
// sent to the host when it does: the host decides what the end means.
func NewGrowing(o Options) (Model, error) {
	g := &doc.Growing{}
	m, err := New(g.Snapshot(), o)
	if err != nil {
		return Model{}, err
	}
	m.grow = g
	return m, nil
}

// Append adds text to a reader made by NewGrowing. It does nothing for any other
// reader and once the document is closed.
func (m *Model) Append(text string) tea.Cmd {
	if m.grow == nil {
		return nil
	}
	m.grow.Append(text)
	return m.refresh()
}

// Section starts a new section in a reader made by NewGrowing.
func (m *Model) Section(title string) tea.Cmd {
	if m.grow == nil {
		return nil
	}
	m.grow.Section(title)
	return m.refresh()
}

// Close ends the document of a reader made by NewGrowing.
func (m *Model) Close() tea.Cmd {
	if m.grow == nil {
		return nil
	}
	m.grow.Close()
	return m.refresh()
}

func (m *Model) refresh() tea.Cmd {
	m.doc = m.grow.Snapshot()
	if m.opts.Log != nil {
		m.opts.Log.Debug("growing document", "id", m.opts.ID, "words", m.doc.WordCount(),
			"behind", m.doc.WordCount()-m.in.Pos()-1, "open", m.doc.Open())
	}
	next, cmd := m.in.Update(tui.GrowMsg{Doc: m.doc})
	m.in = next.(tui.Model)
	return tea.Batch(cmd, m.reports())
}
