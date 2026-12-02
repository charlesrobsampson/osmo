package conversation

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc/convo"
	"github.com/charlesrobsampson/osmo/internal/converse"
	labelrec "github.com/charlesrobsampson/osmo/internal/convo"
	"github.com/charlesrobsampson/osmo/internal/follow"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
	"github.com/charlesrobsampson/osmo/reader"
)

// endKey is the key that ends a conversation, outside the text being typed.
const endKey = "ctrl+d"

// Model is one conversation in a pane. Copies of a Model are the same
// conversation at the moment of the copy; keep the one Update returns.
type Model struct {
	in   reader.Model
	stop *stopper
}

// stopper ends what the component started, once, however many copies of the
// Model call Close.
type stopper struct {
	once    sync.Once
	feed    *follow.Feed
	adapter converse.Adapter
	err     error
}

type clock struct{ reader.Clock }

func (c clock) NewTimer(d time.Duration) timing.Timer { return c.Clock.NewTimer(d) }

func clockOf(c reader.Clock) timing.Clock {
	if c == nil {
		return timing.RealClock{}
	}
	return clock{c}
}

// New makes a conversation with o.Adapter on the other side. It starts without
// focus: the host calls Focus when the pane has the keys, and SetSize before
// the first View. On an error the adapter is closed.
func New(o Options) (Model, error) {
	if o.Adapter == nil {
		return Model{}, errors.New("conversation: no adapter")
	}
	fail := func(err error) (Model, error) {
		o.Adapter.Close()
		return Model{}, err
	}
	now := clockOf(o.Clock)
	log := o.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	follower, err := convo.NewFollowerWith(o.Read)
	if err != nil {
		return fail(fmt.Errorf("conversation read options: %w", err))
	}
	var feed *follow.Feed
	if input := o.Adapter.Input(); input.Reader != nil {
		feed = follow.NewStream(follower, input.Reader, now, log)
		thinking, _ := o.Adapter.(converse.ThinkingToggle)
		feed.SetThinking(thinking)
	} else if feed, err = follow.NewFile(follower, input.Path, now, log); err != nil {
		return fail(fmt.Errorf("follow conversation: %w", err))
	}

	ro := o.Reader
	ro.ID, ro.Clipboard = o.ID, o.Clipboard
	ro.Store, ro.Key = o.Store, o.Key
	if ro.Mode == "" {
		ro.Mode = "page"
	}
	result := feed.Result()
	osmo := ro.OsmoProgramTune
	ro.OsmoProgramTune = func(to *tui.Options, pacing *timing.Config) {
		to.Conversation, to.Feed = result, feed
		to.Reply = newReplier(o.Adapter, log, now)
		if agent, ok := o.Adapter.(converse.Agent); ok {
			to.Agent, to.Files = agent, o.Files
		}
		to.SpeakerLabel, to.Timestamps, to.Location = o.SpeakerLabel, o.Timestamps, o.Location
		if labels, ok := o.Store.(LabelStore); ok {
			to.Labeler, to.AssumeRightAfter = labelSink{labels}, o.AssumeRightAfter
		}
		if o.Edit != nil {
			to.Edit = o.Edit
		}
		to.Seed, to.EndKey = o.Seed, endKey
		to.Quit = func(d tui.Done) tea.Cmd {
			reason := Quit
			if !d.Saved {
				reason = QuitWithoutSaving
			}
			return func() tea.Msg { return DoneMsg{ID: o.ID, Reason: reason, Pos: d.Pos} }
		}
		if osmo != nil {
			osmo(to, pacing)
		}
	}
	in, err := reader.New(result.Doc(), ro)
	if err != nil {
		feed.Close()
		return fail(fmt.Errorf("conversation: %w", err))
	}
	return Model{in: in, stop: &stopper{feed: feed, adapter: o.Adapter}}, nil
}

// Init starts the conversation: it follows the other side and sends the seed.
func (m Model) Init() tea.Cmd { return m.in.Init() }

// Update handles a message the host forwards. Keys, mouse and paste only count
// while the conversation has focus; timers and answers of its own commands
// always count.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	m.in, cmd = m.in.Update(msg)
	return m, cmd
}

// SetSize gives the conversation its pane.
func (m *Model) SetSize(w, h int) { m.in.SetSize(w, h) }

// Focus says the pane has the keys.
func (m *Model) Focus() { m.in.Focus() }

// Blur says it does not. The returned command saves what needs saving.
func (m *Model) Blur() tea.Cmd { return m.in.Blur() }

// Focused says whether the pane has the keys.
func (m Model) Focused() bool { return m.in.Focused() }

// Needs is what the host's View must ask the terminal for.
func (m Model) Needs() reader.Needs { return m.in.Needs() }

// View draws the pane.
func (m Model) View() tea.View { return m.in.View() }

// Render draws the pane as text.
func (m Model) Render() string { return m.in.Render() }

// Close stops following and closes the adapter, which ends the agent it
// started. It is safe to call more than once.
func (m Model) Close() error {
	m.stop.once.Do(func() {
		m.stop.feed.Close()
		m.stop.err = m.stop.adapter.Close()
	})
	return m.stop.err
}

// labelSink gives the host's store the labels in the public shape.
type labelSink struct{ LabelStore }

func (s labelSink) Record(l labelrec.Label) error {
	return s.LabelStore.Record(Label{Turn: l.Turn, ID: l.ID, Verdict: string(l.Verdict), Source: string(l.Source)})
}
