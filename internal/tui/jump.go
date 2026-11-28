package tui

import (
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// jump moves to pos as a large jump, which Options.Jump hears about.
func (m *Model) jump(pos int) {
	from := m.engine.Pos()
	m.engine.Seek(pos)
	if m.engine.Pos() == from {
		return
	}
	m.marks.data.Trail.Push(from)
	m.marks.saved = false
	if m.opts.Jump != nil {
		m.opts.Jump(from, m.engine.Pos())
	}
}

func init() {
	register(feature{name: "jump", actions: map[keys.Action]func(*Model) tea.Cmd{
		keys.Top: func(m *Model) tea.Cmd {
			m.jump(0)
			return nil
		},
		keys.Bottom: func(m *Model) tea.Cmd {
			if latest, ok := m.latestTurn(); ok {
				m.jump(latest)
				return nil
			}
			m.jump(max(m.doc.WordCount()-1, 0))
			return nil
		},
		keys.HeadingPrev: func(m *Model) tea.Cmd {
			if i := sort.Search(m.doc.HeadingCount(), func(i int) bool { return m.heading(i).Pos >= m.engine.Pos() }); i > 0 {
				m.jump(m.heading(max(i-max(m.matcher.Count(), 1), 0)).Pos)
			}
			return nil
		},
		keys.HeadingNext: func(m *Model) tea.Cmd {
			if i := m.headingAfter(m.engine.Pos()); i < m.doc.HeadingCount() {
				m.jump(m.heading(min(i+max(m.matcher.Count(), 1)-1, m.doc.HeadingCount()-1)).Pos)
			}
			return nil
		},
		keys.Percent: func(m *Model) tea.Cmd {
			n := m.doc.WordCount()
			if count := m.matcher.Count(); count > 0 {
				m.jump(min(min(count, 100)*n/100, max(n-1, 0)))
			}
			return nil
		},
	}})
}
