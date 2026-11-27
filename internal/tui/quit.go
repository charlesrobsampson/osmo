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

// quitKeyName is the key to press again to quit: the shortest one bound to it.
func (m Model) quitKeyName() string {
	var names []string
	for name, act := range m.keymap {
		if act == keys.Quit {
			names = append(names, name)
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return names[0]
}

// quit remembers the place and ends the program.
func (m *Model) quit() tea.Cmd {
	m.endHold()
	m.stop()
	m.save()
	return tea.Quit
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
	return tea.Quit, ""
}

// writeQuit is :wq and :wqa.
func (m *Model) writeQuit(args []string) (tea.Cmd, string) {
	return m.saveAndQuit(args, false)
}

// writeQuitIfChanged is :x: like :wq, but it only writes when a part asked
// for has unsaved changes.
func (m *Model) writeQuitIfChanged(args []string) (tea.Cmd, string) {
	return m.saveAndQuit(args, true)
}

func (m *Model) saveAndQuit(args []string, onlyIfChanged bool) (tea.Cmd, string) {
	parts, name, err := parseWriteArgs(args)
	switch {
	case err != nil:
		return nil, err.Error()
	case name != "":
		return nil, "-n saves a named layout or theme and does not quit: use :w -l -n name, then :q"
	}
	if onlyIfChanged && parts.without(ext[saveState](*m, saveExt).unsaved) == parts {
		return m.quit(), ""
	}
	if _, err := m.writeParts(parts, ""); err != nil {
		return nil, err.Error()
	}
	return m.quit(), ""
}
