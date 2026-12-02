package main

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/conversation"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/reader"
)

// pane is the component the program runs in the terminal: a reader, or a
// conversation. Each is a value, so a step returns the one to keep.
type pane interface {
	init() tea.Cmd
	update(tea.Msg) (pane, tea.Cmd)
	resize(w, h int) pane
	view() tea.View
	done(tea.Msg) bool
}

type readerPane struct{ m reader.Model }

func (p readerPane) init() tea.Cmd { return p.m.Init() }
func (p readerPane) update(msg tea.Msg) (pane, tea.Cmd) {
	var cmd tea.Cmd
	p.m, cmd = p.m.Update(msg)
	return p, cmd
}
func (p readerPane) resize(w, h int) pane { p.m.SetSize(w, h); return p }
func (p readerPane) view() tea.View       { return p.m.View() }
func (p readerPane) done(msg tea.Msg) bool {
	_, ok := msg.(reader.DoneMsg)
	return ok
}

type conversationPane struct{ m conversation.Model }

func (p conversationPane) init() tea.Cmd { return p.m.Init() }
func (p conversationPane) update(msg tea.Msg) (pane, tea.Cmd) {
	var cmd tea.Cmd
	p.m, cmd = p.m.Update(msg)
	return p, cmd
}
func (p conversationPane) resize(w, h int) pane { p.m.SetSize(w, h); return p }
func (p conversationPane) view() tea.View       { return p.m.View() }
func (p conversationPane) done(msg tea.Msg) bool {
	_, ok := msg.(conversation.DoneMsg)
	return ok
}

// program is the Bubble Tea model the osmo command runs around the component:
// it owns the terminal, which the component leaves to its host.
type program struct {
	pane      pane
	altScreen bool
}

func newProgram(r reader.Model, altScreen bool) program {
	r.Focus()
	return program{pane: readerPane{r}, altScreen: altScreen}
}

func newConversationProgram(c conversation.Model, altScreen bool) program {
	c.Focus()
	return program{pane: conversationPane{c}, altScreen: altScreen}
}

func (p program) Init() tea.Cmd { return p.pane.init() }

func (p program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.pane = p.pane.resize(msg.Width, msg.Height)
		return p, nil
	case reader.PositionMsg, reader.HeadingMsg:
		return p, nil
	default:
		if p.pane.done(msg) {
			return p, tea.Quit
		}
	}
	var cmd tea.Cmd
	p.pane, cmd = p.pane.update(msg)
	return p, cmd
}

func (p program) View() tea.View {
	v := p.pane.view()
	v.AltScreen = p.altScreen
	return v
}

type clockOf struct{ timing.Clock }

func (c clockOf) NewTimer(d time.Duration) reader.Timer { return c.Clock.NewTimer(d) }

// readerClock is the clock the environment polls by, for the component; nil
// stays the real clock.
func readerClock(c timing.Clock) reader.Clock {
	if c == nil {
		return nil
	}
	return clockOf{c}
}
