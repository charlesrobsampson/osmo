package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// commandSpec is one word of the command line: what runs it and what :help commands
// says about it. The help is built from this table, so a command cannot lack it.
type commandSpec struct {
	name    string
	usage   string
	about   string
	example string
	run     func(m *Model, args []string) (tea.Cmd, string)
}

// commands lists every command in the order the help and the unknown-command
// message give them.
func commands() []commandSpec {
	return []commandSpec{
		{"set", ":set key=value ... [-w]", "change a setting, or show it with :set key? ; -w also writes the change to the config",
			":set wpm=400 -w",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.set(args) }},
		{"map", ":map [action [keys...|none]]", "list the keys, show an action's keys, or move an action to other keys",
			":map peek p",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.mapKeys(args) }},
		{"move", ":move pane edge", "move a pane to the left, right, up or down edge; the panes are reader, tree, stats and keys",
			":move tree right",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.movePanes(args) }},
		{"resize", ":resize pane +n|-n", "grow or shrink a pane by cells",
			":resize tree +5",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.resizePanes(args) }},
		{"w", ":w [-l] [-c] [-k] [-s] [--all] [-n name]", "write to the config: -l layout, -c colors, -k keys, -s settings, --all everything (the default); -n names a layout or theme with -l or -c",
			":w -l -n work",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.write(args) }},
		{"e!", ":e!", "discard changes: back to the settings, keys and layout of the start or the last save",
			":e!",
			func(m *Model, _ []string) (tea.Cmd, string) { return nil, m.discard() }},
		{"q", ":q", "quit, unless there are unsaved changes",
			":q",
			func(m *Model, _ []string) (tea.Cmd, string) {
				next, cmd := m.act(keys.Quit)
				*m = next
				return cmd, ""
			}},
		{"q!", ":q!", "quit and drop unsaved changes",
			":q!",
			func(m *Model, _ []string) (tea.Cmd, string) {
				m.endHold()
				m.stop()
				return tea.Quit, ""
			}},
		{"help", ":help [commands|setting]", "show the keys; commands explains every command; a setting name says what it does",
			":help commands",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.commandHelp(args) }},
	}
}

// unknownCommand is the message for a word that is not a command.
func unknownCommand(name string) string {
	names := make([]string, 0, len(commands()))
	for _, c := range commands() {
		names = append(names, c.name)
	}
	last := len(names) - 1
	return fmt.Sprintf("unknown command %q; try %s or %s", name, strings.Join(names[:last], ", "), names[last])
}
