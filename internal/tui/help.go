package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

const helpExt = "help"

// helpState is the full help: whether it is open and the first line shown.
type helpState struct {
	open     bool
	commands bool // the page of commands instead of the keys
	top      int
}

func helpOpen(m Model) bool { return ext[helpState](m, helpExt).open }

// helpLines is every key: the home keymap by feature, then the keys of peek,
// the tree and the other views, which only work inside them. Lines are not
// wrapped, so their number does not depend on the screen.
func (m Model) helpLines() []string {
	if ext[helpState](m, helpExt).commands {
		lines := []string{"osmo commands", ""}
		for _, c := range commands() {
			lines = append(lines, c.usage)
			for _, l := range strings.Split(c.about, "\n") {
				lines = append(lines, "  "+l)
			}
			lines = append(lines, "  example: "+c.example, "")
		}
		return lines[:len(lines)-1]
	}
	lines := []string{"osmo keys", ""}
	for _, g := range m.keyGroups() {
		lines = append(lines, g.name)
		for _, e := range g.entries {
			if e.note != "" {
				e.text += " (" + e.note + ")"
			}
			lines = append(lines, "  "+e.text)
		}
		lines = append(lines, "")
	}
	view := ""
	for _, c := range keys.Contexts() {
		seqs := m.keysOf(c.Action)
		for _, k := range c.Fixed {
			if !slices.Contains(seqs, k) {
				seqs = append(seqs, k)
			}
		}
		if len(seqs) == 0 {
			continue
		}
		if c.View != view {
			view = c.View
			lines = append(lines, "in "+view)
		}
		lines = append(lines, "  "+strings.Join(seqs, " or ")+" "+c.Text)
	}
	return lines
}

// helpRange is how far the help can scroll: the first line of the last page.
func (m Model) helpRange() int { return max(len(m.helpLines())-m.paneRows(), 0) }

func (m *Model) openHelp(commandsPage bool) {
	m.stop()
	m.endHold()
	setExt(m, helpExt, helpState{open: true, commands: commandsPage})
}

func init() {
	register(feature{name: "help",
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			h := ext[helpState](m, helpExt)
			if !h.open {
				return m, nil, false
			}
			name := keyName(msg)
			act := m.keymap[name]
			switch {
			case act == keys.Quit:
				return m, nil, false
			case name == "esc" || act == keys.Help:
				h.open = false
			case name == "down" || act == keys.HoldForward:
				h.top++
			case name == "up" || act == keys.HoldBack:
				h.top--
			case name == "home":
				h.top = 0
			case name == "end":
				h.top = m.helpRange()
			case name == "pgdown":
				h.top += m.paneRows()
			case name == "pgup":
				h.top -= m.paneRows()
			}
			setExt(&m, helpExt, h)
			return m, nil, true
		},
		modal: helpOpen,
		side: func(m Model, rows int) ([]string, int, bool) {
			h := ext[helpState](m, helpExt)
			if !h.open {
				return nil, 0, false
			}
			lines := m.helpLines()
			out := make([]string, rows)
			for i := range out {
				if h.top+i < len(lines) {
					out[i] = lines[h.top+i]
				}
				out[i] = padCells(cond.Truncate(out[i], m.width, ellipsis), m.width)
			}
			return out, m.width, true
		},
		status: func(m Model) (string, string) {
			h := ext[helpState](m, helpExt)
			if !h.open {
				return "", ""
			}
			pct := 100
			if r := m.helpRange(); r > 0 {
				pct = h.top * 100 / r
			}
			return "", cond.Truncate(fmt.Sprintf("%s or esc closes%s%d%%", strings.Join(m.keysOf(keys.Help), " or "), sep, pct), m.width, "")
		},
		sync: func(m Model) Model {
			if h := ext[helpState](m, helpExt); h.open {
				h.top = min(max(h.top, 0), m.helpRange())
				setExt(&m, helpExt, h)
			}
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Help: func(m *Model) tea.Cmd {
				m.openHelp(false)
				return nil
			},
		}})
}
