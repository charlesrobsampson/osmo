package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/render"
)

// GrowMsg gives the reader a later snapshot of a document that is still being
// written. Its words begin with the words of the one before.
type GrowMsg struct{ Doc *doc.Document }

func (m Model) grown(msg GrowMsg) (Model, tea.Cmd) {
	m.doc = msg.Doc
	m.grows++
	m.treeItems = treeItems(msg.Doc)
	m.treeLabelCells = widestLabel(m.treeItems)
	m.tree = m.tree.SetItems(m.treeItems)
	m.treeCur = -2
	m.engine.Grow(msg.Doc)
	return m, nil
}

// waitingMark puts the marker two rows under the word, below pivot mode's guide,
// while the reader is waiting for words to come. A pane with no row there shows
// it in the status instead.
func (m Model) waitingMark(lines []string, width int) []string {
	if !m.playing || !m.atHead {
		return lines
	}
	if at := wordRow(len(lines)) + 2; at < len(lines) {
		lines[at] = centered(m.waitingGlyph(), width)
	}
	return lines
}

func (m Model) waitingGlyph() string {
	if m.opts.Color {
		return render.Waiting
	}
	return render.WaitingPlain
}
