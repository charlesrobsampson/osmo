package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// wpmStep is how much s and f change the speed.
const wpmStep = 25

func (m Model) togglePlay() (Model, tea.Cmd) {
	if m.playing {
		m.stop()
		return m, nil
	}
	if m.engine.Pos() >= m.doc.WordCount() {
		return m, nil // at the end: nothing to play
	}
	m.playing = true
	return m, m.wait()
}

// sentenceAt is the sentence the reader is in; the last one at the end.
func (m Model) sentenceAt() (int, bool) {
	n := m.doc.WordCount()
	if n == 0 {
		return 0, false
	}
	return m.doc.SentenceOf(min(m.engine.Pos(), n-1))
}

// prevSentence is the start of the current sentence, or of the one before when
// already at a start.
func (m Model) prevSentence() int {
	pos := m.engine.Pos()
	s, ok := m.sentenceAt()
	if !ok {
		return pos
	}
	span, _ := m.doc.Sentence(s)
	if pos > span.Start || s == 0 {
		return span.Start
	}
	prev, _ := m.doc.Sentence(s - 1)
	return prev.Start
}

// nextSentence is the start of the next sentence, or the last word when there
// is none.
func (m Model) nextSentence() int {
	pos := m.engine.Pos()
	s, ok := m.sentenceAt()
	if !ok {
		return pos
	}
	if next, ok := m.doc.Sentence(s + 1); ok {
		return next.Start
	}
	return max(m.doc.WordCount()-1, 0)
}

func init() {
	register(feature{name: "core", actions: map[keys.Action]func(*Model) tea.Cmd{
		keys.Quit: func(m *Model) tea.Cmd {
			if warning := m.unsavedWarning(); warning != "" {
				m.say(warning)
				return nil
			}
			m.endHold()
			m.stop()
			m.save()
			return tea.Quit
		},
		keys.PlayPause: func(m *Model) tea.Cmd {
			m.endHold()
			next, cmd := m.togglePlay()
			*m = next
			return cmd
		},
		keys.Slower: func(m *Model) tea.Cmd {
			m.engine.SetWPM(m.engine.Config().WPM - wpmStep)
			return nil
		},
		keys.Faster: func(m *Model) tea.Cmd {
			m.engine.SetWPM(m.engine.Config().WPM + wpmStep)
			return nil
		},
		keys.SentencePrev: func(m *Model) tea.Cmd {
			for range max(m.matcher.Count(), 1) {
				from := m.engine.Pos()
				m.engine.Seek(m.prevSentence())
				if m.engine.Pos() == from {
					break
				}
			}
			return nil
		},
		keys.SentenceNext: func(m *Model) tea.Cmd {
			for range max(m.matcher.Count(), 1) {
				from := m.engine.Pos()
				m.engine.Seek(m.nextSentence())
				if m.engine.Pos() == from {
					break
				}
			}
			return nil
		},
	}})
}
