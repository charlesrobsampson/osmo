package main

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/reader"
)

// program is the Bubble Tea model the osmo command runs around the reader
// component: it owns the terminal, which the component leaves to its host.
type program struct {
	reader    reader.Model
	altScreen bool
}

func newProgram(r reader.Model, altScreen bool) program {
	r.Focus()
	return program{reader: r, altScreen: altScreen}
}

func (p program) Init() tea.Cmd { return p.reader.Init() }

func (p program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.reader.SetSize(msg.Width, msg.Height)
		return p, nil
	case reader.DoneMsg:
		return p, tea.Quit
	case reader.PositionMsg, reader.HeadingMsg:
		return p, nil
	}
	var cmd tea.Cmd
	p.reader, cmd = p.reader.Update(msg)
	return p, cmd
}

func (p program) View() tea.View {
	v := p.reader.View()
	v.AltScreen = p.altScreen
	return v
}
