// Command host is a small program that embeds the osmo reader: a list of
// documents on the left, and the one chosen read in a pane on the right.
package main

import (
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/charlesrobsampson/osmo/reader"
)

const listWidth = 28

// host is the program: it owns the terminal, the list and the quit key. The
// reader only has the pane, and the keys while the pane is focused.
type host struct {
	files         []string
	cursor        int
	store         reader.Store
	user          reader.Options // the person's own osmo config; the host's choices go over it
	open          *reader.Model
	openPath      string
	breadcrumb    string
	width, height int
	err           string
}

func newHost(files []string, store reader.Store) host {
	return host{files: files, store: store}
}

func (h host) Init() tea.Cmd { return nil }

func (h host) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		h.width, h.height = size.Width, size.Height
		if h.open != nil {
			h.open.SetSize(h.paneSize())
		}
	}
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		return h, tea.Quit
	}
	switch msg := msg.(type) {
	case reader.DoneMsg:
		h.open, h.breadcrumb = nil, ""
		return h, nil
	case reader.HeadingMsg:
		h.breadcrumb = h.crumb(msg.Heading)
	case tea.KeyPressMsg:
		if h.open != nil && h.open.Focused() {
			break
		}
		switch msg.String() {
		case "j", "down":
			h.cursor = min(h.cursor+1, len(h.files)-1)
		case "k", "up":
			h.cursor = max(h.cursor-1, 0)
		case "enter":
			return h.openCurrent()
		case "q":
			return h, tea.Quit
		}
		return h, nil
	}
	// The host hands everything else to the reader, which tells its own
	// timers and answers from the rest.
	if h.open != nil {
		next, cmd := h.open.Update(msg)
		h.open = &next
		cmds = append(cmds, cmd)
	}
	return h, tea.Batch(cmds...)
}

func (h host) openCurrent() (tea.Model, tea.Cmd) {
	if len(h.files) == 0 {
		return h, nil
	}
	path := h.files[h.cursor]
	r, err := reader.FromPath(path, reader.Options{ID: path, Store: h.store}.Over(h.user))
	if err != nil {
		h.err = err.Error()
		return h, nil
	}
	h.err, h.openPath = "", path
	h.open = &r
	h.open.SetSize(h.paneSize())
	h.open.Focus()
	h.breadcrumb = h.crumb(reader.Heading{})
	if cur, ok := h.open.Heading(); ok {
		h.breadcrumb = h.crumb(cur)
	}
	return h, h.open.Init()
}

// crumb is the document's name and the section the reader is in.
func (h host) crumb(sec reader.Heading) string {
	name := strings.TrimSuffix(filepath.Base(h.openPath), filepath.Ext(h.openPath))
	if sec.Title == "" {
		return name
	}
	return name + " › " + sec.Title
}

// paneSize is the room left of the list, under the breadcrumb row.
func (h host) paneSize() (w, rows int) {
	return max(h.width-listWidth-1, 1), max(h.height-1, 1)
}

func (h host) View() tea.View {
	pw, rows := h.paneSize()
	list := make([]string, rows)
	for i := range rows {
		cell := ""
		if i < len(h.files) {
			cell = "  " + filepath.Base(h.files[i])
			if i == h.cursor {
				cell = "> " + cell[2:]
			}
		}
		if i == rows-1 && h.err != "" {
			cell = h.err
		}
		list[i] = ansi.Truncate(cell, listWidth, "") + strings.Repeat(" ", max(listWidth-ansi.StringWidth(cell), 0))
	}
	pane := make([]string, rows)
	var inner tea.View
	if h.open != nil {
		inner = h.open.View()
		copy(pane, strings.Split(inner.Content, "\n"))
	}
	lines := []string{ansi.Truncate(h.breadcrumb, max(h.width, 1), "")}
	for i := range rows {
		lines = append(lines, list[i]+"│"+ansi.Truncate(pane[i], pw, ""))
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	v.MouseMode = inner.MouseMode
	v.KeyboardEnhancements = inner.KeyboardEnhancements
	return v
}
