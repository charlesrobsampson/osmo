package main

import (
	"io"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/charlesrobsampson/osmo/conversation"
)

const listWidth = 28

// host is the program: it owns the terminal, the list and the quit key. The
// conversation only has the pane, and the keys while it is focused: tab moves
// them between the list and the pane, and ctrl+d in the pane ends it.
type host struct {
	items         []string
	cursor        int
	open          *conversation.Model
	width, height int
	status        string
}

func newHost(items []string) host { return host{items: items} }

func (h host) Init() tea.Cmd { return nil }

func (h host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		h.width, h.height = size.Width, size.Height
		if h.open != nil {
			h.open.SetSize(h.paneSize())
		}
	}
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		h.closeOpen()
		return h, tea.Quit
	}
	switch msg := msg.(type) {
	case conversation.DoneMsg:
		h.closeOpen()
		h.status = "conversation closed"
		return h, nil
	case tea.KeyPressMsg:
		if h.open != nil && h.open.Focused() {
			break // the keys are the conversation's
		}
		switch msg.String() {
		case "j", "down":
			h.cursor = min(h.cursor+1, len(h.items)-1)
		case "k", "up":
			h.cursor = max(h.cursor-1, 0)
		case "enter":
			return h.openCurrent()
		case "tab":
			if h.open != nil {
				h.open.Focus()
			}
		case "q":
			h.closeOpen()
			return h, tea.Quit
		}
		return h, nil
	}
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "tab" {
		return h, h.open.Blur()
	}
	if h.open == nil {
		return h, nil
	}
	next, cmd := h.open.Update(msg)
	h.open = &next
	return h, cmd
}

func (h *host) closeOpen() {
	if h.open != nil {
		h.open.Close()
		h.open = nil
	}
}

func (h host) openCurrent() (tea.Model, tea.Cmd) {
	if len(h.items) == 0 {
		return h, nil
	}
	h.closeOpen()
	agent, err := conversation.Lines("echo", startEcho, nil)
	if err != nil {
		h.status = err.Error()
		return h, nil
	}
	c, err := conversation.New(conversation.Options{ID: h.items[h.cursor], Adapter: agent, Seed: h.items[h.cursor]})
	if err != nil {
		h.status = err.Error()
		return h, nil
	}
	h.open, h.status = &c, ""
	h.open.SetSize(h.paneSize())
	h.open.Focus()
	return h, h.open.Init()
}

// paneSize is the room left of the list, under the status row.
func (h host) paneSize() (w, rows int) {
	return max(h.width-listWidth-1, 1), max(h.height-1, 1)
}

func (h host) View() tea.View {
	pw, rows := h.paneSize()
	var pane []string
	var inner tea.View
	if h.open != nil {
		inner = h.open.View()
		pane = strings.Split(inner.Content, "\n")
	}
	lines := []string{ansi.Truncate(h.status, max(h.width, 1), "")}
	for i := range rows {
		cell := ""
		if i < len(h.items) {
			cell = "  " + h.items[i]
			if i == h.cursor {
				cell = "> " + cell[2:]
			}
		}
		cell = ansi.Truncate(cell, listWidth, "")
		cell += strings.Repeat(" ", max(listWidth-ansi.StringWidth(cell), 0))
		right := ""
		if i < len(pane) {
			right = ansi.Truncate(pane[i], pw, "")
		}
		lines = append(lines, cell+"│"+right)
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.MouseMode = inner.MouseMode
	v.KeyboardEnhancements = inner.KeyboardEnhancements
	return v
}

// startEcho is the agent the example talks to: it answers every line it is
// given with the same words. A real host runs a command here.
func startEcho(string) (conversation.Process, error) {
	outR, outW := io.Pipe()
	inR, inW := io.Pipe()
	e := &echo{out: outR, in: inW, closers: []io.Closer{outW, inR, inW}}
	go func() {
		defer outW.Close()
		buf := make([]byte, 4096)
		for {
			n, err := inR.Read(buf)
			for _, line := range strings.Split(strings.TrimSpace(string(buf[:n])), "\n") {
				if line != "" {
					io.WriteString(outW, "You said: "+line+"\n")
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return e, nil
}

type echo struct {
	out     io.Reader
	in      io.Writer
	once    sync.Once
	closers []io.Closer
}

func (e *echo) Stdout() io.Reader { return e.out }
func (e *echo) Stdin() io.Writer  { return e.in }
func (e *echo) Close() error {
	e.once.Do(func() {
		for _, c := range e.closers {
			c.Close()
		}
	})
	return nil
}
