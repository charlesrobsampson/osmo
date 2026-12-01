package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/edit"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/converse"
	"github.com/charlesrobsampson/osmo/internal/keys"
)

const (
	replyExt = "reply"

	// replyQuoteLines is the most lines of the turn shown above the draft.
	replyQuoteLines = 30
)

// Replier adds a turn to the conversation being followed and says its id. The host
// builds it over the file, so the model never opens a file itself. Check says
// before the person writes whether Append can work, so a reply is never lost to a
// file that cannot take it.
type Replier interface {
	Check() error
	Append(text string) (id string, err error)
}

// replyTracker is the reply's tracker when the Replier keeps one.
func replyTracker(m Model) *converse.Tracker {
	if t, ok := m.opts.Reply.(interface{ Tracker() *converse.Tracker }); ok {
		return t.Tracker()
	}
	return nil
}

func turnRoles(turns []convo.Turn) []string {
	roles := make([]string, len(turns))
	for i, t := range turns {
		roles[i] = t.Role
	}
	return roles
}

// replyState is what the reply feature keeps between messages.
type replyState struct {
	editing bool
	note    string // the status row's message, until the next key
}

// repliedMsg is the answer of the command that wrote a reply.
type repliedMsg struct {
	id    string
	err   error
	roles []string // the roles of the conversation's turns when the reply went out
}

// cannotReply says why a reply cannot be started, or "" when it can.
func (m Model) cannotReply() string {
	switch {
	case ext[replyState](m, replyExt).editing:
		return "a reply is already open"
	case m.opts.Conversation == nil:
		return "reply needs a followed conversation: osmo --follow file"
	case m.opts.Reply == nil:
		return "cannot reply here: " + m.opts.ReplyWhy
	}
	if err := m.opts.Reply.Check(); err != nil {
		return "cannot reply here: " + err.Error()
	}
	return ""
}

// sendReply hands a reply to the replier in a command, so a slow send never
// holds the screen.
func (m Model) sendReply(text string) tea.Cmd {
	reply, roles := m.opts.Reply, turnRoles(ext[followState](m, followExt).turns)
	return func() tea.Msg {
		id, err := reply.Append(text)
		return repliedMsg{id: id, err: err, roles: roles}
	}
}

func (m *Model) startReply() tea.Cmd {
	st := ext[replyState](*m, replyExt)
	switch why := m.cannotReply(); {
	case why != "":
		st.note = why
	default:
		fol := ext[followState](*m, followExt)
		pos := m.engine.Pos()
		if it, ok := m.tree.Selected(); ok && m.treeOpen && m.treeFocus {
			pos = it.Value
		}
		quote := ""
		if i := turnAt(fol.turns, pos); i >= 0 || len(fol.turns) > 0 {
			t := fol.turns[max(i, 0)]
			quote = "Replying to " + t.Speaker
			if t.ID != "" {
				quote += " (" + t.ID + ")"
			}
			quote += "\n\n" + m.spanText(t.Words, true)
			if lines := strings.Split(quote, "\n"); len(lines) > replyQuoteLines {
				quote = strings.Join(lines[:replyQuoteLines], "\n") + "\n…"
			}
		}
		if h, ok := m.opts.Reply.(interface{ Hint() string }); ok && h.Hint() != "" {
			quote += "\n\n" + h.Hint()
		}
		m.stop()
		m.endHold()
		st.editing = true
		setExt(m, replyExt, st)
		open := m.opts.Edit
		if open == nil {
			open = edittea.Cmd
		}
		// NoFallback: a person with no editor set is told, not dropped into vi.
		return open(edit.Request{Context: quote, Comment: "# ", Title: "osmo reply", NoFallback: true})
	}
	setExt(m, replyExt, st)
	return nil
}

func (m Model) editorDone(msg edittea.DoneMsg) (Model, tea.Cmd) {
	st := ext[replyState](m, replyExt)
	if !st.editing {
		return m, nil // an editor that is not ours
	}
	st.editing = false
	switch {
	case errors.Is(msg.Err, edit.ErrNoEditor) || errors.Is(msg.Err, edit.ErrEditorDetaches):
		st.note = msg.Err.Error()
		if m.opts.Agent != nil {
			st.note += ", or use I to reply in place"
		}
	case msg.Err != nil:
		st.note = "reply: " + msg.Err.Error()
	case msg.Exit == -1:
		st.note = "editor was stopped: reply not sent"
	case msg.Exit != 0:
		st.note = fmt.Sprintf("editor exited with status %d: reply not sent", msg.Exit)
	case msg.Result.Cancelled || strings.TrimSpace(msg.Result.Text) == "":
		st.note = "reply cancelled"
	default:
		setExt(&m, replyExt, st)
		return m, m.sendReply(msg.Result.Text)
	}
	setExt(&m, replyExt, st)
	return m, nil
}

func (m Model) replied(msg repliedMsg) Model {
	st := ext[replyState](m, replyExt)
	switch {
	case msg.err != nil && replyTracker(m) != nil:
		st.note = "reply not sent: " + msg.err.Error()
	case msg.err != nil:
		st.note = "reply not saved: " + msg.err.Error()
	case msg.id == "":
		st.note = "reply sent" // the sender allocates ids; the turn shows when it is in the conversation
	default:
		st.note = "replied as " + msg.id
	}
	if t := replyTracker(m); t != nil && msg.err == nil {
		t.Sent(msg.roles)
	}
	setExt(&m, replyExt, st)
	return m
}

func init() {
	register(feature{name: "reply",
		key: func(m Model, _ tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if st := ext[replyState](m, replyExt); st.note != "" {
				st.note = ""
				setExt(&m, replyExt, st)
			}
			return m, nil, false
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.Reply: func(m *Model) tea.Cmd { return m.startReply() },
		}})
}
