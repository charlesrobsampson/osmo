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

// sibling is heading i moved by n steps (backwards for a negative n) among the
// headings with the same parent, skipping the deeper ones; fewer when the
// group ends first. -1 when it cannot move at all.
func (m Model) sibling(i, n int) int {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	parent := m.heading(i).Parent
	found := -1
	for j := i + step; j > parent && j < m.doc.HeadingCount() && n > 0; j += step {
		if step > 0 && parent >= 0 && m.heading(j).Level <= m.heading(parent).Level {
			break
		}
		if m.heading(j).Parent == parent {
			found, n = j, n-1
		}
	}
	return found
}

// parentLevel finds the section n steps (backwards when dir is -1) from the
// parent of the heading at the parent's level, to leave the group the heading is in.
func (m Model) parentLevel(dir int) func(i, n int) int {
	return func(i, n int) int {
		if parent := m.heading(i).Parent; parent >= 0 {
			return m.sibling(parent, dir*n)
		}
		return -1
	}
}

// goSection moves to the section pick finds from the one the tree's selection
// is on while the tree has the keys, else from the one being read. It says why
// when there is no such section.
func (m *Model) goSection(pick func(i, count int) int, none string) {
	i := -1
	switch {
	case m.doc.HeadingCount() == 0:
	case m.treeShown() && m.tree.sel < len(m.treeRows):
		i = m.treeRows[m.tree.sel]
	default:
		i = currentItem(m.treeItems, m.engine.Pos())
	}
	if i < 0 {
		m.say("no section here")
		return
	}
	to := pick(i, max(m.matcher.Count(), 1))
	switch {
	case to < 0:
		m.say(none)
	case m.treeShown():
		m.tree = m.tree.Select(m.rowOf(to))
	default:
		m.jump(m.heading(to).Pos)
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
		keys.HeadingParent: func(m *Model) tea.Cmd {
			m.goSection(func(i, _ int) int { return m.heading(i).Parent }, "no parent: this is a top section")
			return nil
		},
		keys.HeadingSiblingNext: func(m *Model) tea.Cmd {
			m.goSection(func(i, n int) int { return m.sibling(i, n) }, "no next section at this level")
			return nil
		},
		keys.HeadingSiblingPrev: func(m *Model) tea.Cmd {
			m.goSection(func(i, n int) int { return m.sibling(i, -n) }, "no previous section at this level")
			return nil
		},
		keys.HeadingGroupNext: func(m *Model) tea.Cmd {
			m.goSection(m.parentLevel(1), "no next section at the parent's level")
			return nil
		},
		keys.HeadingGroupPrev: func(m *Model) tea.Cmd {
			m.goSection(m.parentLevel(-1), "no previous section at the parent's level")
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
