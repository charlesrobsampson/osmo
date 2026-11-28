package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/cells"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/render"
)

// Long is how the pivot reader shows a long token (see cells.Parts).
type Long int

const (
	LongTicker Long = iota // the whole token on one line, the part being read marked
	LongSplit              // each part as a flash of its own
	LongWhole              // one flash, moved by the window keys when it does not fit
	longModes
)

// DefaultLongLen is the width in cells over which a token is long.
const DefaultLongLen = 14

var longNames = [longModes]string{"ticker", "split", "whole"}

var longMeanings = [longModes]string{
	"the whole token on a line, the part being read marked",
	"each part as its own word",
	"one flash; < > slide the view along a word wider than the screen",
}

const longExample = "cmd/jybe/queue_test.go"

func (l Long) String() string { return longNames[l] }

// ParseLong reads the name of a Long as String gives it.
func ParseLong(s string) (Long, error) {
	for l, name := range longNames {
		if s == name {
			return Long(l), nil
		}
	}
	return 0, fmt.Errorf("long %q is not one of ticker, split, whole", s)
}

const (
	longExt     = "long"
	longNoteExt = "long-note"
)

// longState is what the user changed after the model was made: the setting, and
// how far the window on a whole token is moved, for the word at.
type longState struct {
	mode  Long
	set   bool
	shift int
	at    int
}

func (m Model) long() longState {
	s := ext[longState](m, longExt)
	if !s.set {
		s.mode = m.opts.Long
	}
	return s
}

func (m Model) longLen() int {
	if m.opts.LongLen > 0 {
		return m.opts.LongLen
	}
	return DefaultLongLen
}

// moveWindow moves the window on a whole token by half the reader's width.
func moveWindow(dir int) func(*Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		s := m.long()
		if s.mode != LongWhole || m.mode != modePivot {
			return nil
		}
		width := m.paneWidth()
		lo, hi := render.ShiftRange(m.word(), width)
		s.shift = min(max(s.shift+dir*max(width/2, 1), lo), hi)
		setExt(m, longExt, s)
		return nil
	}
}

func init() {
	register(feature{name: "long",
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.LongCycle: func(m *Model) tea.Cmd {
				s := m.long()
				s.mode, s.set, s.shift = (s.mode+1)%longModes, true, 0
				setExt(m, longExt, s)
				setExt(m, longNoteExt, fmt.Sprintf("long words: %s (%s), e.g. %s", s.mode, longMeanings[s.mode], longExample))
				return nil
			},
			keys.WindowLeft:  moveWindow(-1),
			keys.WindowRight: moveWindow(1),
		},
		key: func(m Model, _ tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if ext[string](m, longNoteExt) != "" {
				setExt(&m, longNoteExt, "")
			}
			return m, nil, false
		},
		status: func(m Model) (string, string) {
			if note := ext[string](m, longNoteExt); note != "" {
				return "", cond.Truncate(note, m.width, ellipsis)
			}
			if m.long().mode == LongWhole && m.mode == modePivot && !m.peek.open {
				if lo, hi := render.ShiftRange(m.word(), m.paneWidth()); lo != hi {
					return "", "< > slide"
				}
			}
			return "", ""
		},
		body: func(m Model, rows, width int) ([]string, bool) {
			if m.peek.open || m.mode != modePivot || m.doc.WordCount() == 0 {
				return nil, false
			}
			s, word := m.long(), m.word()
			if s.mode == LongWhole {
				return aroundWord(rows, width, render.Window(word, s.shift, width, m.style()), m.style()), true
			}
			parts := cells.Parts(word, m.longLen())
			if len(parts) < 2 {
				return nil, false
			}
			cur := min(m.engine.Part(), len(parts)-1)
			if s.mode == LongSplit {
				return aroundWord(rows, width, render.Pivot(parts[cur].Text, width, m.style()), m.style()), true
			}
			texts := make([]string, len(parts))
			for i, p := range parts {
				texts[i] = p.Text
			}
			return aroundWord(rows, width, render.Token(texts, cur, width, m.style()), m.style()), true
		},
		// The engine steps through parts only when they are shown, so a part is never
		// waited for without being seen.
		sync: func(m Model) Model {
			s := m.long()
			want := 0
			if m.mode == modePivot && s.mode != LongWhole {
				want = m.longLen()
			}
			if cfg := m.engine.Config(); cfg.PartLen != want {
				cfg.PartLen = want
				m.engine.SetConfig(cfg)
			}
			if pos := m.engine.Pos(); pos != s.at {
				s.at, s.shift, s.set = pos, 0, true
				setExt(&m, longExt, s)
			}
			return m
		}})
}
