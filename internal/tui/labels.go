package tui

import (
	"maps"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	labelrec "github.com/charlesrobsampson/osmo/internal/convo"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

const (
	labelsExt = "labels"

	// labelCheckEvery is how often the assume-right setting looks at the clock.
	labelCheckEvery = time.Second
)

// Labeler keeps what the person said about a guess. The host builds it over its
// own file, so the model never opens one. It is only asked when a label is
// given, so a host that is never asked creates nothing.
type Labeler interface {
	Record(labelrec.Label) error
}

// labelState is what the labels feature keeps between messages. The maps are
// copied when they change, as the model is passed by value.
type labelState struct {
	given   map[string]labelrec.Verdict // turns the person labelled
	assumed map[string]bool             // turns recorded as right for want of an objection
	pending map[string]bool             // assumed labels being written, so a tick does not repeat one
	dwell   map[string]time.Duration    // time spent in each guessed turn the reader has left
	at      string                      // key of the turn the reader is in, "" before the first
	since   time.Time                   // when the reader came to it
	note    string                      // the status row's message, until the next key
}

// labeledMsg is the answer of the command that wrote a label.
type labeledMsg struct {
	owner   *timing.Engine
	key     string
	verdict labelrec.Verdict
	source  labelrec.Source
	err     error
}

type labelTickMsg struct{ owner *timing.Engine }

// turnKey names a turn across messages: its id, or its place when it has none.
func turnKey(i int, t convo.Turn) string {
	if t.ID != "" {
		return t.ID
	}
	return "#" + strconv.Itoa(i)
}

// with is a copy of mp with k set; the model is passed by value, so the maps a
// message changes must not be shared with the copies before it.
func with[V any](mp map[string]V, k string, v V) map[string]V {
	next := maps.Clone(mp)
	if next == nil {
		next = map[string]V{}
	}
	next[k] = v
	return next
}

func without(mp map[string]bool, k string) map[string]bool {
	next := maps.Clone(mp)
	delete(next, k)
	return next
}

func (m Model) labelTick() tea.Cmd {
	if m.opts.Labeler == nil || m.opts.AssumeRightAfter <= 0 {
		return nil
	}
	owner := m.engine
	return tea.Tick(labelCheckEvery, func(time.Time) tea.Msg { return labelTickMsg{owner} })
}

func (m Model) record(i int, t convo.Turn, v labelrec.Verdict, src labelrec.Source) tea.Cmd {
	// "from: name" is what osmo adds to say who spoke, not part of the turn.
	text := strings.TrimPrefix(m.spanText(t.Words, true), "from: "+t.Speaker+"\n\n")
	l := labelrec.Label{Turn: i, ID: t.ID, Verdict: v, Source: src, Text: text}
	owner, labeler, key := m.engine, m.opts.Labeler, turnKey(i, t)
	return func() tea.Msg {
		return labeledMsg{owner: owner, key: key, verdict: v, source: src, err: labeler.Record(l)}
	}
}

func (m *Model) label(v labelrec.Verdict) tea.Cmd {
	st := ext[labelState](*m, labelsExt)
	defer func() { setExt(m, labelsExt, st) }()
	fol := ext[followState](*m, followExt)
	pos := m.engine.Pos()
	if it, ok := m.tree.Selected(); ok && m.treeOpen && m.treeFocus {
		pos = it.Value
	}
	i := max(turnAt(fol.turns, pos), 0)
	switch {
	case m.opts.Conversation == nil:
		st.note = "labels need a followed conversation: osmo --follow file"
	case m.opts.Labeler == nil:
		st.note = "cannot label here: this host keeps no labels"
	case len(fol.turns) == 0 || !fol.turns[i].Guess:
		st.note = "only a turn marked ? can be labelled"
	case st.given[turnKey(i, fol.turns[i])] == v:
		st.note = "already marked " + string(v)
	default:
		return m.record(i, fol.turns[i], v, labelrec.Manual)
	}
	return nil
}

func (m Model) labeled(msg labeledMsg) Model {
	st := ext[labelState](m, labelsExt)
	if msg.source == labelrec.Assumed {
		st.pending = without(st.pending, msg.key)
	}
	switch {
	case msg.err != nil:
		st.note = "label not saved: " + msg.err.Error()
	case msg.source == labelrec.Assumed:
		st.assumed = with(st.assumed, msg.key, true)
	case msg.source == labelrec.Manual:
		st.given = with(st.given, msg.key, msg.verdict)
		st.note = "marked " + string(msg.verdict)
	}
	setExt(&m, labelsExt, st)
	return m
}

// dueLabels records, as right, every guessed turn the reader has been in for
// the whole time of the setting without a label.
func (m Model) dueLabels() (Model, tea.Cmd) {
	if m.opts.Labeler == nil || m.opts.AssumeRightAfter <= 0 {
		return m, nil
	}
	st := ext[labelState](m, labelsExt)
	now := m.clock.Now()
	var cmds []tea.Cmd
	for i, t := range ext[followState](m, followExt).turns {
		key := turnKey(i, t)
		if !t.Guess || st.assumed[key] || st.pending[key] || st.given[key] != "" {
			continue
		}
		spent := st.dwell[key]
		if key == st.at {
			spent += now.Sub(st.since)
		}
		if spent < m.opts.AssumeRightAfter {
			continue
		}
		st.pending = with(st.pending, key, true)
		cmds = append(cmds, m.record(i, t, labelrec.Right, labelrec.Assumed))
	}
	setExt(&m, labelsExt, st)
	return m, tea.Batch(append(cmds, m.labelTick())...)
}

func init() {
	register(feature{name: "labels",
		key: func(m Model, _ tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if st := ext[labelState](m, labelsExt); st.note != "" {
				st.note = ""
				setExt(&m, labelsExt, st)
			}
			return m, nil, false
		},
		sync: func(m Model) Model {
			if m.opts.Labeler == nil || m.opts.AssumeRightAfter <= 0 {
				return m
			}
			st := ext[labelState](m, labelsExt)
			turns := ext[followState](m, followExt).turns
			key := ""
			if i := turnAt(turns, m.engine.Pos()); i >= 0 {
				key = turnKey(i, turns[i])
			}
			if key == st.at {
				return m
			}
			now := m.clock.Now()
			if st.at != "" {
				st.dwell = with(st.dwell, st.at, st.dwell[st.at]+now.Sub(st.since))
			}
			st.at, st.since = key, now
			setExt(&m, labelsExt, st)
			return m
		},
		actions: map[keys.Action]func(*Model) tea.Cmd{
			keys.LabelRight: func(m *Model) tea.Cmd { return m.label(labelrec.Right) },
			keys.LabelWrong: func(m *Model) tea.Cmd { return m.label(labelrec.Wrong) },
		}})
}
