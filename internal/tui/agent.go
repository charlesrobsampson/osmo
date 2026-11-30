package tui

import (
	"slices"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

const (
	agentExt = "agent"

	// maxChoices is how many candidates a Tab that cannot finish the word lists.
	maxChoices = 12
)

const noAgent = "no agent here: osmo agent claude"

// agentState is the inline reply prompt and what the steering of the agent
// said last.
type agentState struct {
	note      string
	prompting bool
	line      string
	choices   string // the candidates a Tab could not choose between
	history   []string
	at        int // index in history while browsing; len(history) is a new line
}

// agentUpdateMsg says the agent's info changed or a request of ours was
// refused; closed says the agent is gone.
type agentUpdateMsg struct {
	err    error
	closed bool
}

// agentDoneMsg is the answer of a command that steered the agent.
type agentDoneMsg struct{ err error }

func (m Model) waitAgent() tea.Cmd {
	agent := m.opts.Agent
	if agent == nil {
		return nil
	}
	return func() tea.Msg {
		u, open := <-agent.Updates()
		return agentUpdateMsg{err: u.Err, closed: !open}
	}
}

func (m Model) agentUpdated(msg agentUpdateMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		st := ext[agentState](m, agentExt)
		st.note = msg.err.Error()
		setExt(&m, agentExt, st)
	}
	if msg.closed {
		return m, nil
	}
	return m, m.waitAgent()
}

func (m Model) agentDone(msg agentDoneMsg) Model {
	if msg.err != nil {
		st := ext[agentState](m, agentExt)
		st.note = msg.err.Error()
		setExt(&m, agentExt, st)
	}
	return m
}

// agentStatus is the mode and model of the agent, for the status row.
func agentStatus(m Model) string {
	if m.opts.Agent == nil {
		return ""
	}
	info := m.opts.Agent.Info()
	var fields []string
	for _, f := range []string{info.PermissionMode, info.Model} {
		if f != "" {
			fields = append(fields, f)
		}
	}
	return strings.Join(fields, sep)
}

// steer runs a request to the agent in a command, so a slow child never holds
// the screen. It says why there is nothing to steer when there is no agent.
func (m *Model) steer(do func(converse.Agent) error) tea.Cmd {
	agent := m.opts.Agent
	if agent == nil {
		m.setAgentNote(noAgent)
		return nil
	}
	return func() tea.Msg { return agentDoneMsg{err: do(agent)} }
}

func (m *Model) setAgentNote(note string) {
	st := ext[agentState](*m, agentExt)
	st.note = note
	setExt(m, agentExt, st)
}

func (m *Model) cycleMode() tea.Cmd {
	if m.opts.Agent == nil {
		m.setAgentNote(noAgent)
		return nil
	}
	current := m.opts.Agent.Info().PermissionMode
	if current == "" {
		m.setAgentNote("the agent has not said its mode yet")
		return nil
	}
	next := converse.PermissionModes[(slices.Index(converse.PermissionModes, current)+1)%len(converse.PermissionModes)]
	return m.steer(func(a converse.Agent) error { return a.SetMode(next) })
}

func (m *Model) openInlineReply() {
	if why := m.cannotReply(); why != "" {
		st := ext[replyState](*m, replyExt)
		st.note = why
		setExt(m, replyExt, st)
		return
	}
	m.peek = peek{}
	m.endHold()
	m.stop()
	st := ext[agentState](*m, agentExt)
	st.prompting, st.line, st.choices, st.at = true, "", "", len(st.history)
	setExt(m, agentExt, st)
}

// replyKey handles a key while the inline reply has the keys.
func (m Model) replyKey(msg tea.KeyPressMsg) (Model, tea.Cmd) {
	st := ext[agentState](m, agentExt)
	st.choices = ""
	var cmd tea.Cmd
	switch msg.String() {
	case "ctrl+c":
		st.prompting = false
		setExt(&m, agentExt, st)
		return m.act(keys.Quit)
	case "esc":
		st.prompting = false
	case "enter":
		st.prompting = false
		text := strings.TrimSpace(st.line)
		if text == "" {
			break
		}
		if len(st.history) == 0 || st.history[len(st.history)-1] != text {
			st.history = append(slices.Clip(st.history), text)
		}
		if why := m.cannotReply(); why != "" {
			st.note = why
			break
		}
		cmd = m.sendReply(text)
	case "tab":
		line, options := m.complete(st.line)
		st.line = line
		st.choices = strings.Join(options[:min(len(options), maxChoices)], "  ")
	case "backspace":
		if r := []rune(st.line); len(r) > 0 {
			st.line = string(r[:len(r)-1])
		}
	case "ctrl+u":
		st.line = ""
	case "up", "ctrl+p":
		if len(st.history) > 0 {
			st.at = max(st.at-1, 0)
			st.line = st.history[st.at]
		}
	case "down", "ctrl+n":
		st.at = min(st.at+1, len(st.history))
		st.line = ""
		if st.at < len(st.history) {
			st.line = st.history[st.at]
		}
	default:
		st.line += msg.Text
	}
	setExt(&m, agentExt, st)
	return m, cmd
}

// complete finishes the word the person is typing: a slash command at the
// start of the reply from what the agent has, or an @ path from the files. One
// candidate completes the word, several complete what they share and are
// returned for the person to choose from.
func (m Model) complete(line string) (string, []string) {
	start := strings.LastIndexAny(line, " \t") + 1
	word := line[start:]
	var candidates []string
	switch {
	case strings.HasPrefix(word, "/") && start == 0 && m.opts.Agent != nil:
		candidates = converse.Slash(m.opts.Agent.Info(), word)
	case strings.HasPrefix(word, "@") && m.opts.Files != nil:
		candidates = m.opts.Files(word)
	}
	switch len(candidates) {
	case 0:
		return line, nil
	case 1:
		end := " "
		if strings.HasSuffix(candidates[0], "/") {
			end = ""
		}
		return line[:start] + candidates[0] + end, nil
	}
	common := candidates[0]
	for _, c := range candidates[1:] {
		for !strings.HasPrefix(c, common) {
			_, size := utf8.DecodeLastRuneInString(common)
			common = common[:len(common)-size]
		}
	}
	return line[:start] + common, candidates
}

// prompt is the line with a cursor, cut at its start to fit so the end being
// typed stays in view.
func (s agentState) prompt(width int) string {
	tail := []rune(s.line)
	line := "reply> " + string(tail) + "_"
	for cellWidth(line) > width && len(tail) > 0 {
		tail = tail[1:]
		line = "reply> …" + string(tail) + "_"
	}
	return cond.Truncate(line, width, "")
}

func init() {
	register(feature{name: agentExt,
		key: func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			st := ext[agentState](m, agentExt)
			if !st.prompting {
				if st.note != "" {
					st.note = ""
					setExt(&m, agentExt, st)
				}
				return m, nil, false
			}
			next, cmd := m.replyKey(msg)
			return next, cmd, true
		},
		modal: func(m Model) bool { return ext[agentState](m, agentExt).prompting },
		status: func(m Model) (string, string) {
			st := ext[agentState](m, agentExt)
			if !st.prompting {
				return "", ""
			}
			return st.choices, st.prompt(m.width)
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.ReplyInline: func(m *Model) tea.Cmd { m.openInlineReply(); return nil },
			keys.CycleMode:   func(m *Model) tea.Cmd { return m.cycleMode() },
			keys.Interrupt:   func(m *Model) tea.Cmd { return m.steer(converse.Agent.Interrupt) },
			keys.SetModel: func(m *Model) tea.Cmd {
				if m.opts.Agent == nil {
					m.setAgentNote(noAgent)
					return nil
				}
				m.openCommandLine()
				s := ext[cmdState](*m, cmdExt)
				s.line = "model "
				setExt(m, cmdExt, s)
				return nil
			},
		}})
}

func (m *Model) modeCommand(args []string) (tea.Cmd, string) {
	switch {
	case m.opts.Agent == nil:
		return nil, noAgent
	case len(args) == 0:
		return nil, "mode: " + m.opts.Agent.Info().PermissionMode + " (" + strings.Join(converse.PermissionModes, ", ") + ")"
	case len(args) > 1:
		return nil, ":mode takes one mode: " + strings.Join(converse.PermissionModes, ", ")
	}
	return m.steer(func(a converse.Agent) error { return a.SetMode(args[0]) }), ""
}

func (m *Model) modelCommand(args []string) (tea.Cmd, string) {
	switch {
	case m.opts.Agent == nil:
		return nil, noAgent
	case len(args) == 0:
		return nil, "model: " + m.opts.Agent.Info().Model
	}
	return m.steer(func(a converse.Agent) error { return a.SetModel(strings.Join(args, " ")) }), ""
}
