package tui

import (
	"context"
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// Options says how the model draws itself.
type Options struct {
	// Color turns on colors and the faint status line. Off, the screen is plain
	// text with the same layout, for terminals without color.
	Color bool

	// AltScreen draws on the alternate screen, so the reader leaves the
	// scrollback as it found it. Off for terminals that do not have one.
	AltScreen bool
}

// advanceMsg is the result of one wait for the next word. gen says which play
// it belongs to, so the answer to a play that was paused or replaced is ignored.
type advanceMsg struct {
	gen  int
	pos  int
	done bool
	err  error
}

// Model is the reader screen. The reading position lives in the timing engine
// and nowhere else, so nothing the model does on resize can move it.
type Model struct {
	doc    *doc.Document
	engine *timing.Engine
	opts   Options

	width, height int
	playing       bool
	gen           int
	cancel        context.CancelFunc
}

// New makes a model paused at the engine's position. A nil document is an empty one.
func New(d *doc.Document, e *timing.Engine, opts Options) Model {
	if d == nil {
		d = &doc.Document{}
	}
	return Model{doc: d, engine: e, opts: opts}
}

// Playing reports whether the reader is advancing.
func (m Model) Playing() bool { return m.playing }

// Init starts nothing: the reader is paused at the start.
func (m Model) Init() tea.Cmd { return nil }

// Update handles keys, resizes and the engine's word advances.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.key(msg)
	case advanceMsg:
		if !m.playing || msg.gen != m.gen {
			return m, nil
		}
		if msg.err != nil || msg.done {
			m.stop()
			return m, nil
		}
		return m, m.wait()
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		m.stop()
		return m, tea.Quit
	case " ", "space":
		if m.playing {
			m.stop()
			return m, nil
		}
		if m.engine.Pos() >= m.doc.WordCount() {
			return m, nil // at the end: nothing to play
		}
		m.playing = true
		return m, m.wait()
	}
	return m, nil
}

// stop pauses. Cancelling the wait lets the engine keep the share of the word's
// delay not yet spent, so resuming does not start the word over.
func (m *Model) stop() {
	m.playing = false
	m.gen++
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
}

// wait starts a wait for the next word under a new generation.
func (m *Model) wait() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.gen++
	gen, e := m.gen, m.engine
	return func() tea.Msg {
		pos, done, err := e.Next(ctx)
		return advanceMsg{gen: gen, pos: pos, done: done, err: err}
	}
}

// headingAt is the title of the last heading at or before pos, or "" if none.
func (m Model) headingAt(pos int) string {
	h := m.doc.Headings
	i := sort.Search(len(h), func(i int) bool { return h[i].Pos > pos })
	if i == 0 {
		return ""
	}
	return h[i-1].Title
}
