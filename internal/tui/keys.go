package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/keys/hold"
)

// WithKeymap returns the model using km. The hold keys follow it.
func (m Model) WithKeymap(km keys.Keymap) Model {
	m.keymap = km
	m.matcher = keys.NewMatcher(km)
	m.newHold()
	return m
}

// keyName is the name the keymap knows a key press by.
func keyName(msg tea.KeyPressMsg) string {
	if msg.Text == " " {
		return "space"
	}
	if msg.Text != "" {
		return msg.Text
	}
	return msg.String()
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.Key()
	if m.search.prompting {
		return m.searchKey(msg)
	}
	if m.peek.open {
		if next, ok := m.peekKey(keyName(msg)); ok {
			next.matcher.Reset()
			return next, nil
		}
	}
	if m.search.query != "" {
		if next, ok := m.resultsKey(keyName(msg)); ok {
			next.matcher.Reset()
			return next, nil
		}
	}
	if m.treeShown() {
		if next, ok := m.treeKey(keyName(msg)); ok {
			next.matcher.Reset()
			return next, nil
		}
	}
	if m.isHoldKey(k) {
		m.matcher.Reset()
		kind := hold.Press
		if k.IsRepeat {
			kind = hold.Repeat
		}
		return m.holdEvent(hold.Event{Key: k.Code, Kind: kind, Mods: holdMods(k.Mod)})
	}
	res, act := m.matcher.Feed(keyName(msg))
	if res != keys.Match {
		return m, nil
	}
	return m.act(act)
}

func (m Model) keyRelease(msg tea.KeyReleaseMsg) (tea.Model, tea.Cmd) {
	k := tea.Key(msg)
	if !m.protocol || m.treeShown() || m.peek.open || m.search.prompting || !m.isHoldKey(k) {
		return m, nil
	}
	return m.holdEvent(hold.Event{Key: k.Code, Kind: hold.Release})
}

// act does what a matched key says.
func (m Model) act(a keys.Action) (Model, tea.Cmd) {
	h, ok := action(a)
	if !ok {
		return m, nil
	}
	cmd := h(&m)
	return m, cmd
}

// keyboardEnhancements is what the reader asks the terminal for. Release events
// of plain letter keys only come with "all keys as escape codes", and then the
// typed text only with "associated text".
func keyboardEnhancements() tea.KeyboardEnhancements {
	return tea.KeyboardEnhancements{
		ReportEventTypes:           true,
		ReportAllKeysAsEscapeCodes: true,
		ReportAssociatedText:       true,
	}
}
