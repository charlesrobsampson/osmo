package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/converse"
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
		{"set", ":set key=value ... [-w]", "change a setting; :set key? shows it\n-w also writes the change to the config",
			":set wpm=400 -w",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.set(args) }},
		{"map", ":map [action [keys...|none]]", "alone: list the keys\nwith an action: show its keys\nwith keys after it: move the action to them, or none",
			":map peek p",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.mapKeys(args) }},
		{"move", ":move pane edge", "move a pane to the left, right, up or down edge\nthe panes are reader, tree, stats and keys",
			":move tree right",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.movePanes(args) }},
		{"resize", ":resize pane [height|width] +n|-n", "change a row's height or a pane's width by cells\na number alone is the height (it was the width)",
			":resize tree width +5",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.resizePanes(args) }},
		{"w", ":w [-l] [-c] [-k] [-s] [--all] [-n name]", "write to the config\n-l layout, -c colors, -k keys, -s settings\n--all everything, which is the default\n-n name saves a layout or theme under a name,\nwith -l or -c",
			":w -l -n work",
			func(m *Model, args []string) (tea.Cmd, string) { return nil, m.write(args) }},
		{"e!", ":e!", "discard changes: back to the settings, keys and\nlayout of the start or the last save",
			":e!",
			func(m *Model, _ []string) (tea.Cmd, string) { return nil, m.discard() }},
		{"q", ":q", "quit, unless there are unsaved changes\nthe quit key twice quits too, saving nothing",
			":q",
			(*Model).quitCommand},
		{"q!", ":q!", "quit and drop unsaved changes",
			":q!",
			(*Model).forceQuit},
		{"wq", ":wq [-l] [-c] [-k] [-s] [--all]", "save as :w does, then quit\nif the save fails, stay and say why",
			":wq -s",
			func(m *Model, a []string) (tea.Cmd, string) { return m.saveAndQuit("wq", a) }},
		{"x", ":x [-l] [-c] [-k] [-s] [--all]", "like :wq, but only saves what has unsaved changes",
			":x",
			func(m *Model, a []string) (tea.Cmd, string) { return m.saveAndQuit("x", a) }},
		{"qa", ":qa", "the same as :q",
			":qa",
			(*Model).quitCommand},
		{"qa!", ":qa!", "the same as :q!",
			":qa!",
			(*Model).forceQuit},
		{"wqa", ":wqa [-l] [-c] [-k] [-s] [--all]", "the same as :wq",
			":wqa",
			func(m *Model, a []string) (tea.Cmd, string) { return m.saveAndQuit("wq", a) }},
		{"mode", ":mode [default|acceptEdits|plan]", "with osmo agent: switch the agent's permission mode\nalone: show the mode",
			":mode plan",
			(*Model).modeCommand},
		{"model", ":model [name]", "with osmo agent: switch the agent's model\nalone: show the model",
			":model sonnet",
			(*Model).modelCommand},
		{"interrupt", ":interrupt", "with osmo agent: stop what the agent is doing",
			":interrupt",
			func(m *Model, _ []string) (tea.Cmd, string) { return m.steer(converse.Agent.Interrupt), "" }},
		{"explore", ":explore", "leave the document for the file explorer, on its folder\nesc or the quit key there comes back to the same word",
			":explore",
			func(m *Model, _ []string) (tea.Cmd, string) { return m.explore() }},
		{"Ex", ":Ex", "the same as :explore",
			":Ex",
			func(m *Model, _ []string) (tea.Cmd, string) { return m.explore() }},
		{"help", ":help [commands|setting]", "show the keys\ncommands explains every command\na setting name says what that setting does",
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
