package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/search"
)

const (
	snippetBefore = 2 // words of context before a match
	snippetAfter  = 6 // and after it
)

// searchState is the search prompt and its results. The zero value is closed.
type searchState struct {
	idx       *search.Index // built on the first search
	prompting bool          // the prompt has the keys
	open      bool          // the results take the tree slot
	query     string
	matches   []search.Match
	results   list // snippets; Value is the match's position
	from      int  // where the reader was when / was pressed, for Esc
}

// openSearch pauses the reader and starts an empty prompt.
func (m *Model) openSearch() {
	m.peek = peek{} // the prompt takes every key, so peek cannot stay open under it
	m.endHold()
	m.stop()
	if m.search.idx == nil {
		m.search.idx = search.New(m.doc)
	}
	m.search.from = m.engine.Pos()
	m.search.prompting, m.search.open = true, true
	m.setQuery("")
}

// closeSearch forgets the query and results.
func (m *Model) closeSearch() {
	m.search = searchState{idx: m.search.idx}
}

// setQuery searches and selects the first match at or after where the prompt
// was opened, wrapping to the first.
func (m *Model) setQuery(q string) {
	s := &m.search
	s.query = q
	s.matches = s.idx.Find(q)
	items := make([]listItem, len(s.matches))
	for i, mt := range s.matches {
		start, end := max(mt.Pos-snippetBefore, 0), min(mt.Pos+mt.Words+snippetAfter, len(m.doc.Words))
		words := make([]string, 0, end-start)
		for _, w := range m.doc.Words[start:end] {
			words = append(words, w.Text)
		}
		items[i] = listItem{Text: strings.Join(words, " "), Value: mt.Pos}
	}
	s.results = newList(items).Resize(m.sideRows(0))
	if len(items) > 0 {
		first := sort.Search(len(items), func(i int) bool { return items[i].Value >= s.from })
		s.results = s.results.Center(first % len(items))
	}
}

// searchKey handles a key while the prompt has the keys. Every key is text for
// the query except the few that edit or leave it.
func (m Model) searchKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.act(keys.Quit)
	case "esc":
		m.engine.Seek(m.search.from)
		m.closeSearch()
		m.say("back at the start of the search")
	case "enter":
		m.search.prompting = false
		sel, ok := m.search.results.Selected()
		if !ok {
			m.closeSearch()
			break
		}
		m.jump(sel.Value)
		m.search.open = m.slotCols() > 0
	case "up", "ctrl+p":
		m.search.results = m.search.results.Move(-1)
	case "down", "ctrl+n":
		m.search.results = m.search.results.Move(1)
	case "backspace":
		if q := []rune(m.search.query); len(q) > 0 {
			m.setQuery(string(q[:len(q)-1]))
		}
	case "ctrl+u":
		m.setQuery("")
	default:
		m.setQuery(m.search.query + msg.Text)
	}
	return m, nil
}

// resultsKey handles a key while a search is kept after Enter, whether or not
// there is room to show its results: esc and t both close it and keep the new
// place, and the jump trail (,,) goes back to where the search started.
// handled is false for keys the reader should see.
func (m Model) resultsKey(name string) (Model, bool) {
	switch name {
	case "esc":
		hint := ""
		if m.engine.Pos() != m.search.from { // jump pushes nothing when the match is where the reader was
			hint = " (,, goes back)"
		}
		m.closeSearch()
		m.say("search closed, staying here" + hint)
	case "t":
		m.closeSearch()
	default:
		return m, false
	}
	return m, true
}

// stepMatch jumps n matches on from the reader's position, wrapping at the
// ends, in one jump.
func (m Model) stepMatch(forward bool, n int) {
	ms, pos := m.search.matches, m.engine.Pos()
	if len(ms) == 0 {
		return
	}
	for range n {
		var i int
		if forward {
			i = sort.Search(len(ms), func(i int) bool { return ms[i].Pos > pos }) % len(ms)
		} else {
			i = (sort.Search(len(ms), func(i int) bool { return ms[i].Pos >= pos }) - 1 + len(ms)) % len(ms)
		}
		pos = ms[i].Pos
	}
	m.jump(pos)
}

// currentMatch is the index of the match the reader is on, or -1.
func (m Model) currentMatch() int {
	ms, pos := m.search.matches, m.engine.Pos()
	i := sort.Search(len(ms), func(i int) bool { return ms[i].Pos >= pos })
	if i < len(ms) && ms[i].Pos == pos {
		return i
	}
	return -1
}

// syncSearch keeps the results' highlight on the match the reader is on.
func (m *Model) syncSearch() {
	if !m.search.open || m.search.prompting {
		return
	}
	if cur := m.currentMatch(); cur != m.search.results.hi {
		m.search.results = m.search.results.Highlight(cur)
		if cur >= 0 {
			m.search.results = m.search.results.Center(cur)
		}
	}
}

// searchLine is the prompt for the status row: the query, then which result is
// selected out of how many.
func (m Model) searchLine() string {
	count := "no matches"
	if n := len(m.search.matches); n > 0 {
		count = fmt.Sprintf("%d/%d", m.search.results.sel+1, n)
	}
	left, right := "/"+m.search.query+"_", count
	pad := m.width - cellWidth(left) - cellWidth(right)
	if pad < 1 {
		return cond.Truncate(left, m.width, "")
	}
	return left + strings.Repeat(" ", pad) + right
}

// searchLabel names the kept search in the status row: the query and, when the
// reader is on a match, which one.
func (m Model) searchLabel() string {
	n := len(m.search.matches)
	if cur := m.currentMatch(); cur >= 0 {
		return fmt.Sprintf("/%s %d/%d", m.search.query, cur+1, n)
	}
	return fmt.Sprintf("/%s %d", m.search.query, n)
}

func init() {
	register(feature{name: "search",
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if m.search.prompting {
				next, cmd := m.searchKey(msg)
				return next, cmd, true
			}
			if m.search.query != "" {
				next, ok := m.resultsKey(keyName(msg))
				return next, nil, ok
			}
			return m, nil, false
		},
		modal: func(m Model) bool { return m.search.prompting },
		side: func(m Model, rows int) ([]string, int, bool) {
			cols := m.slotCols()
			switch {
			case m.search.prompting && cols == 0:
				return m.search.results.View(m.width, rows, m.opts.Color), m.width, true
			case m.search.open && cols > 0:
				return m.search.results.View(cols, rows, m.opts.Color), cols, true
			}
			return nil, 0, false
		},
		status: func(m Model) (string, string) {
			switch {
			case m.search.prompting:
				return "", m.searchLine()
			case m.search.query != "":
				return m.searchLabel(), ""
			}
			return "", ""
		},
		sync: func(m Model) Model {
			m.search.results = m.search.results.Resize(m.sideRows(0))
			m.syncSearch()
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Search: func(m *Model) tea.Cmd {
				m.openSearch()
				return nil
			},
			keys.SearchNext: func(m *Model) tea.Cmd {
				m.stepMatch(true, max(m.matcher.Count(), 1))
				return nil
			},
			keys.SearchPrev: func(m *Model) tea.Cmd {
				m.stepMatch(false, max(m.matcher.Count(), 1))
				return nil
			},
		}})
}
