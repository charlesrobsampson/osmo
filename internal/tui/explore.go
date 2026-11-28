package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// Return is what the reader gives its host when it leaves for the explorer, to
// come back to the same document as it was left.
type Return struct {
	Path    string // the document, as Options.Path has it
	Session Session
}

// Session is what the reader holds that no file does: the screen, mode and
// keys as they were changed since the last save, and what is unsaved.
type Session struct {
	screen screenState
	mode   readMode
	keymap keys.Keymap
	save   saveState
}

// WithSession returns the model as the session left it, for a reader that
// starts again on the same document.
func (m Model) WithSession(s Session) Model {
	m.mode = s.mode
	m.setScreen(s.screen)
	m = m.withKeymap(s.keymap)
	setExt(&m, saveExt, s.save)
	return m
}

// explore saves the place, then asks the host to show the explorer on this
// document's folder. It answers the message to show when it cannot.
func (m *Model) explore() (tea.Cmd, string) {
	if m.opts.Explore == nil {
		return nil, "no file explorer here: it needs a file and the state directory"
	}
	m.endHold()
	m.stop()
	m.save()
	cmd, err := m.opts.Explore(Return{
		Path:    m.opts.Path,
		Session: Session{m.screen(), m.mode, m.keymap, ext[saveState](*m, saveExt)},
	})
	if err != nil {
		return nil, err.Error()
	}
	return cmd, ""
}

func init() {
	register(feature{name: "explore", actions: map[keys.Action]func(*Model) tea.Cmd{
		keys.Explore: func(m *Model) tea.Cmd {
			cmd, note := m.explore()
			m.say(note)
			return cmd
		},
	}})
}
