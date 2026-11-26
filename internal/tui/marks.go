package tui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/state"
)

const markSnippetWords = 6

type markPending int

const (
	markIdle markPending = iota
	markSetting
	markGoing
)

// markRow is where a row of the marks list leads. path is empty for this
// document; idx is the row's place in the trail.
type markRow struct {
	pos  int
	path string
	idx  int
}

// markState is the marks, the jump trail and the marks list. The model holds
// it by pointer: Model.jump runs on copies of the model and must still record.
type markState struct {
	data    state.Marks
	saved   bool // data is what the last SaveMarks wrote
	pending markPending
	note    string // shown in the status row until the next key
	open    bool
	trail   bool // the list shows the trail, not the marks
	list    list
	rows    []markRow
}

// saveMarks hands the marks to Options.SaveMarks when they changed. A failure
// leaves them unsaved, so the next tick and quit try again.
func (m Model) saveMarks() {
	if m.opts.SaveMarks == nil || m.marks.saved {
		return
	}
	m.marks.saved = m.opts.SaveMarks(m.marks.data) == nil
}

func (m Model) snippet(pos int) string {
	end := min(pos+markSnippetWords, len(m.doc.Words))
	words := make([]string, 0, markSnippetWords)
	for _, w := range m.doc.Words[min(pos, end):end] {
		words = append(words, w.Text)
	}
	return strings.Join(words, " ")
}

// openMark goes to pos in the document at path: here when path is empty or is
// this document, otherwise through Options.OpenDoc.
func (m *Model) openMark(path string, pos int) tea.Cmd {
	if path == "" || path == m.opts.Path {
		m.jump(pos)
		return nil
	}
	if m.opts.OpenDoc == nil {
		m.marks.note = "cannot open " + filepath.Base(path)
		return nil
	}
	cmd, err := m.opts.OpenDoc(path, pos)
	if err != nil {
		m.marks.note = "cannot open " + filepath.Base(path)
		return nil
	}
	m.stop()
	m.endHold()
	m.save()
	return cmd
}

// setMark names the reader's position with r.
func (m *Model) setMark(r rune) {
	pos := min(m.engine.Pos(), max(m.doc.WordCount()-1, 0))
	switch {
	case state.IsLocalMark(r):
		m.marks.data.Set(r, pos)
		m.marks.saved = false
	case state.IsGlobalMark(r) && m.opts.SetGlobal != nil:
		if err := m.opts.SetGlobal(r, pos); err != nil {
			m.marks.note = "cannot save mark " + string(r)
		}
	}
}

// goMark jumps to the mark r.
func (m *Model) goMark(r rune) tea.Cmd {
	switch {
	case state.IsLocalMark(r):
		if pos, ok := m.marks.data.Local[r]; ok {
			return m.openMark("", pos)
		}
	case state.IsGlobalMark(r) && m.opts.Globals != nil:
		if g, ok := m.opts.Globals()[r]; ok {
			return m.openMark(g.Path, g.Pos)
		}
	}
	if state.IsLocalMark(r) || state.IsGlobalMark(r) {
		m.marks.note = "no mark " + string(r)
	}
	return nil
}

// pendingKey handles the key that names a mark, or, after MarkGo, a binding
// that starts with MarkGo's key (the trail steps).
func (m Model) pendingKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	p := m.marks.pending
	m.marks.pending = markIdle
	name := keyName(msg)
	if name == "ctrl+c" {
		return m, nil, false
	}
	if p == markGoing {
		if k, ok := m.keymap.KeyFor(keys.MarkGo); ok {
			if a, bound := m.keymap[string(k)+" "+name]; bound {
				next, cmd := m.act(a)
				return next, cmd, true
			}
		}
	}
	r := []rune(msg.Text)
	if len(r) != 1 {
		return m, nil, true
	}
	if p == markSetting {
		m.setMark(r[0])
		return m, nil, true
	}
	return m, m.goMark(r[0]), true
}

func (m *Model) stepTrail(forward bool) {
	t := &m.marks.data.Trail
	var pos int
	var ok bool
	if forward {
		pos, ok = t.Forward()
	} else {
		pos, ok = t.Back(m.engine.Pos())
	}
	if ok {
		m.marks.saved = false
		m.engine.Seek(pos)
	}
}

// openMarks pauses the reader and shows the list.
func (m *Model) openMarks() {
	m.peek = peek{}
	m.endHold()
	m.stop()
	m.marks.open, m.marks.trail = true, false
	m.fillMarks()
}

// fillMarks builds the rows of the tab being shown.
func (m *Model) fillMarks() {
	s := m.marks
	s.rows = s.rows[:0]
	var items []listItem
	add := func(text string, r markRow) {
		items = append(items, listItem{Text: text, Value: len(s.rows)})
		s.rows = append(s.rows, r)
	}
	hi := -1
	if s.trail {
		entries := s.data.Trail.Entries
		for i := len(entries) - 1; i >= 0; i-- {
			if i == s.data.Trail.Cur {
				hi = len(items)
			}
			add(fmt.Sprintf("%d%%  ", percent(entries[i], m.doc.WordCount()))+m.snippet(entries[i]), markRow{pos: entries[i], idx: i})
		}
	} else {
		names := make([]rune, 0, len(s.data.Local))
		for r := range s.data.Local {
			names = append(names, r)
		}
		globals := map[rune]state.Global{}
		if m.opts.Globals != nil {
			globals = m.opts.Globals()
		}
		for r := range globals {
			names = append(names, r)
		}
		slices.Sort(names)
		for _, r := range names {
			if g, ok := globals[r]; ok {
				if g.Path == m.opts.Path {
					add(string(r)+"  "+m.snippet(g.Pos), markRow{pos: g.Pos})
				} else {
					add(string(r)+"  "+filepath.Base(g.Path), markRow{pos: g.Pos, path: g.Path})
				}
				continue
			}
			add(string(r)+"  "+m.snippet(s.data.Local[r]), markRow{pos: s.data.Local[r]})
		}
	}
	s.list = newList(items).Resize(m.sideRows(1)).Highlight(hi)
}

// marksKey handles a key while the list has the keyboard.
func (m Model) marksKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	s := m.marks
	name := keyName(msg)
	if name == "ctrl+c" || m.keymap[name] == keys.Quit {
		return m.act(keys.Quit)
	}
	switch name {
	case "esc", "M":
		s.open = false
	case "j", "down":
		s.list = s.list.Move(1)
	case "k", "up":
		s.list = s.list.Move(-1)
	case "tab":
		s.trail = !s.trail
		m.fillMarks()
	case "enter":
		it, ok := s.list.Selected()
		if !ok {
			break
		}
		s.open = false
		row := s.rows[it.Value]
		if s.trail {
			s.data.Trail.Cur = row.idx
			s.saved = false
			m.engine.Seek(row.pos)
			break
		}
		return m, m.openMark(row.path, row.pos)
	}
	return m, nil
}

func init() {
	register(feature{name: "marks",
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			m.marks.note = ""
			switch {
			case m.marks.open:
				next, cmd := m.marksKey(msg)
				return next, cmd, true
			case m.marks.pending != markIdle:
				return m.pendingKey(msg)
			}
			return m, nil, false
		},
		modal: func(m Model) bool { return m.marks.open || m.marks.pending != markIdle },
		side: func(m Model, rows int) ([]string, int, bool) {
			if !m.marks.open {
				return nil, 0, false
			}
			cols := m.slotCols()
			if cols == 0 {
				cols = m.width
			}
			header := "  [Marks]  Trail"
			if m.marks.trail {
				header = "  Marks  [Trail]"
			}
			return append([]string{padCells(header, cols)}, m.marks.list.View(cols, rows-1, m.opts.Color)...), cols, true
		},
		status: func(m Model) (string, string) {
			switch {
			case m.marks.open:
				return "", "tab switch · enter go · esc close"
			case m.marks.pending == markSetting:
				return "", "m_"
			case m.marks.pending == markGoing:
				return "", ",_"
			}
			return "", m.marks.note
		},
		sync: func(m Model) Model {
			m.marks.list = m.marks.list.Resize(m.sideRows(1))
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.MarkSet: func(m *Model) tea.Cmd {
				m.endHold()
				m.marks.pending = markSetting
				return nil
			},
			keys.MarkGo: func(m *Model) tea.Cmd {
				m.endHold()
				m.marks.pending = markGoing
				return nil
			},
			keys.JumpBack: func(m *Model) tea.Cmd {
				m.stepTrail(false)
				return nil
			},
			keys.JumpForward: func(m *Model) tea.Cmd {
				m.stepTrail(true)
				return nil
			},
			keys.Marks: func(m *Model) tea.Cmd {
				m.openMarks()
				return nil
			},
		}})
}
