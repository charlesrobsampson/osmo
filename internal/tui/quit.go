package tui

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

const quitExt = "quit"

// quitState carries the offer to quit again from one key press to the next:
// the press that warned sets offered, and only the very next key sees it as
// confirming.
type quitState struct{ offered, confirming bool }

// quitKey passes a key press on, letting the offer of the last key reach only
// this one. Any key but the quit key ends the offer by not being it.
func (m Model) quitKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.opts.EndKey != "" && msg.String() == m.opts.EndKey && !m.typing() {
		cmd := m.quit()
		return m, cmd
	}
	setExt(&m, quitExt, quitState{confirming: ext[quitState](m, quitExt).offered})
	next, cmd := m.key(msg)
	if nm, ok := next.(Model); ok {
		s := ext[quitState](nm, quitExt)
		s.confirming = false
		setExt(&nm, quitExt, s)
		return nm, cmd
	}
	return next, cmd
}

// typing says whether the keys go to text the person is writing.
func (m Model) typing() bool {
	return ext[cmdState](m, cmdExt).open || m.search.prompting ||
		ext[agentState](m, agentExt).prompting || ext[replyState](m, replyExt).editing
}

// quitKeyName is the key to press again to quit: the shortest one bound to it.
func (m Model) quitKeyName() string {
	var names []string
	for name, act := range m.keymap {
		if act == keys.Quit {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "the quit key"
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return names[0]
}

// Done is what a quit action tells Options.Quit.
type Done struct {
	Pos int
	// Saved is false for a quit that leaves the place as it was (:q!).
	Saved bool
}

// end is where every quit action finishes: the host's Options.Quit decides
// what that means, and without one the program ends.
func (m *Model) end(saved bool) tea.Cmd {
	if m.opts.Quit == nil {
		return tea.Quit
	}
	return m.opts.Quit(Done{Pos: m.engine.Pos(), Saved: saved})
}

// quit remembers the place and ends the reading.
func (m *Model) quit() tea.Cmd {
	m.endHold()
	m.stop()
	m.save()
	return m.end(true)
}

// quitFromKey is the quit key: it quits, or warns of unsaved changes and
// offers to quit if the very next key is the quit key again.
func (m *Model) quitFromKey() tea.Cmd {
	warning := m.unsavedWarning()
	if warning == "" || ext[quitState](*m, quitExt).confirming {
		return m.quit()
	}
	m.say(warning + ", " + m.quitKeyName() + " again or :q! to quit without saving")
	setExt(m, quitExt, quitState{offered: true})
	return nil
}

// quitCommand is :q and :qa.
func (m *Model) quitCommand(_ []string) (tea.Cmd, string) {
	if warning := m.unsavedWarning(); warning != "" {
		return nil, warning + ", :q! to quit without saving"
	}
	return m.quit(), ""
}

// forceQuit is :q! and :qa!: it leaves the place as it was.
func (m *Model) forceQuit(_ []string) (tea.Cmd, string) {
	m.endHold()
	m.stop()
	return m.end(false), ""
}

// saveAndQuit is :wq and :x. :x writes only when a part
// asked for has unsaved changes.
func (m *Model) saveAndQuit(cmd string, args []string) (tea.Cmd, string) {
	parts, _, err := parseWriteArgs(cmd, args)
	if err != nil {
		return nil, err.Error()
	}
	if cmd == "x" && parts.without(ext[saveState](*m, saveExt).unsaved) == parts {
		return m.quit(), ""
	}
	if _, err := m.writeParts(parts, ""); err != nil {
		return nil, err.Error()
	}
	return m.quit(), ""
}
