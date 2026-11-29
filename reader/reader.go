package reader

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/state"
	"github.com/charlesrobsampson/osmo/internal/timing"
	"github.com/charlesrobsampson/osmo/internal/tui"
)

// Model is one reader in a pane. Copies of a Model are the same reader at the
// moment of the copy; keep the one Update returns.
type Model struct {
	in      tui.Model
	opts    Options
	doc     *doc.Document
	grow    *doc.Growing // the source of doc, for a reader made by NewGrowing
	focused bool
	heading int // the index last reported by HeadingMsg
	out     *outbox
}

// outbox is where the save callback leaves the position it stored, to be sent
// as a PositionMsg by the Update that caused it.
type outbox struct{ saved *Position }

type clockOf struct{ Clock }

func (c clockOf) NewTimer(d time.Duration) timing.Timer { return c.Clock.NewTimer(d) }

var blockKinds = map[string]doc.BlockKind{
	"table": doc.BlockTable, "code": doc.BlockCode, "image": doc.BlockImage, "diagram": doc.BlockDiagram,
}

// New makes a reader over d. A reader starts without focus: the host calls
// Focus when the pane has the keys, and SetSize before the first View.
func New(d *doc.Document, o Options) (Model, error) {
	if d == nil {
		d = &doc.Document{}
	}
	km, err := keys.FromConfig(cmp.Or(o.KeyPreset, "home"), o.Keys)
	if err != nil {
		return Model{}, fmt.Errorf("reader keys: %w", err)
	}
	if !tui.ValidMode(o.Mode) {
		return Model{}, fmt.Errorf("reader mode %q is not a read mode", o.Mode)
	}
	if o.Preset != "" && layout.PresetIndex(o.Preset) < 0 {
		return Model{}, fmt.Errorf("reader preset %q is not a layout preset", o.Preset)
	}
	blocks := tui.BlockSettings{}
	for name, mode := range o.Blocks {
		kind, ok := blockKinds[name]
		if !ok {
			return Model{}, fmt.Errorf("reader blocks: %q is not a block kind", name)
		}
		if blocks[kind], err = tui.ParseBlockMode(mode); err != nil {
			return Model{}, fmt.Errorf("reader blocks %s: %w", name, err)
		}
	}
	saved := Position{}
	if o.Store != nil && o.Key != "" {
		saved, _ = o.Store.Load(o.Key, d.WordCount())
	}
	start, err := startPos(d, o, saved)
	if err != nil {
		return Model{}, err
	}

	var clock timing.Clock = timing.RealClock{}
	if o.Clock != nil {
		clock = clockOf{o.Clock}
	}
	cfg := timing.DefaultConfig()
	if p := o.Pacing; p != nil {
		cfg.CommaMult, cfg.ClauseMult, cfg.SentenceMult, cfg.ParagraphMult = p.CommaMult, p.ClauseMult, p.SentenceMult, p.ParagraphMult
		cfg.LongWordLen, cfg.LongWordMult, cfg.PartLen, cfg.LongSentenceWords = p.LongWordLen, p.LongWordMult, p.PartLen, p.LongSentenceWords
		cfg.BlockEstimate = time.Duration(p.BlockSeconds * float64(time.Second))
	}
	if wpm := cmp.Or(saved.WPM, o.WPM); wpm != 0 {
		cfg.WPM = wpm
	}
	out := &outbox{}
	m := Model{doc: d, opts: o, out: out}
	to := tui.Options{
		Color:     o.Color && !o.Plain,
		Blocks:    blocks,
		Clock:     clock,
		Mouse:     o.Mouse,
		Mode:      o.Mode,
		Preset:    o.Preset,
		SaveEvery: o.SaveEvery,
		ImageDir:  o.ImageDir,

		ImageResolver: o.ImageResolver,
		Save: func(pos, wpm int) error {
			p := Position{pos, wpm}
			out.saved = &p
			if o.Store == nil || o.Key == "" {
				return nil
			}
			return o.Store.Save(o.Key, p)
		},
		Quit: func(done tui.Done) tea.Cmd {
			reason := Quit
			if !done.Saved {
				reason = QuitWithoutSaving
			}
			return func() tea.Msg { return DoneMsg{ID: o.ID, Reason: reason, Pos: done.Pos} }
		},
	}
	if o.Theme != nil {
		to.Theme = tui.Theme(*o.Theme)
	}
	if o.Viewer != nil {
		to.ImageOpener = block.Opener(o.Viewer)
	}
	if o.Clipboard != nil {
		to.Copy = o.Clipboard
	} else {
		to.Clipboard = func(text string) tea.Cmd { return tea.SetClipboard(text) }
	}
	if ds, ok := o.Store.(dirStore); ok && o.Key != "" {
		to.Marks = ds.s.LoadMarks(o.Key, d.WordCount())
		to.SaveMarks = func(marks state.Marks) error { return ds.s.SaveMarks(o.Key, marks) }
	}
	to.Keymap = km
	if o.OsmoProgramTune != nil {
		o.OsmoProgramTune(&to, &cfg)
	}
	e := timing.New(d, cfg, clock)
	e.Seek(start)
	m.in = tui.New(d, e, to)
	m.heading = m.in.HeadingIndex()
	return m, nil
}

// startPos is where the reader begins: the explicit start, else the saved place.
func startPos(d *doc.Document, o Options, saved Position) (int, error) {
	n := 0
	for _, set := range []bool{o.StartPos != nil, o.StartTitle != "", o.StartHeading != nil} {
		if set {
			n++
		}
	}
	switch {
	case n > 1:
		return 0, errors.New("reader start: give a position, a heading title or a heading index, not several")
	case o.StartPos != nil:
		return min(max(*o.StartPos, 0), d.WordCount()), nil
	case o.StartHeading != nil:
		h, ok := d.Heading(*o.StartHeading)
		if !ok {
			return 0, fmt.Errorf("reader start: no heading %d among %d", *o.StartHeading, d.HeadingCount())
		}
		return h.Pos, nil
	case o.StartTitle != "":
		for i := range d.HeadingCount() {
			if h, _ := d.Heading(i); strings.EqualFold(strings.TrimSpace(h.Title), strings.TrimSpace(o.StartTitle)) {
				return h.Pos, nil
			}
		}
		return 0, fmt.Errorf("reader start: no heading titled %q", o.StartTitle)
	}
	return saved.Pos, nil
}

// FromString reads text, as Markdown when Options.Markdown is set.
func FromString(text string, o Options) (Model, error) {
	parse := doc.ParseText
	if o.Markdown {
		parse = doc.ParseMarkdown
	}
	d, err := parse(strings.NewReader(text))
	if err != nil {
		return Model{}, fmt.Errorf("reader text: %w", err)
	}
	return New(d, o)
}

// FromPath loads the file with doc.Load. Without a Key the absolute path is
// the key, and without an ImageDir the file's folder is.
func FromPath(path string, o Options) (Model, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Model{}, fmt.Errorf("reader path %s: %w", path, err)
	}
	d, err := doc.Load(abs)
	if err != nil {
		return Model{}, fmt.Errorf("reader path %s: %w", path, err)
	}
	o.Key = cmp.Or(o.Key, abs)
	o.ImageDir = cmp.Or(o.ImageDir, filepath.Dir(abs))
	return New(d, o)
}

// Init starts the timer that saves the position and reports it.
func (m Model) Init() tea.Cmd { return m.in.Init() }

// Update handles a message the host forwards. Keys, key releases, mouse and
// paste only count while the reader has focus; a window size is ignored, since
// the pane's size is SetSize's. Timers and answers of its own commands always
// count.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg.(type) {
	case tea.WindowSizeMsg:
		return m, nil
	case tea.KeyPressMsg, tea.KeyReleaseMsg, tea.MouseMsg, tea.PasteMsg:
		if !m.focused {
			return m, nil
		}
	}
	switch msg := msg.(type) {
	case AppendMsg:
		if msg.ID != m.opts.ID {
			return m, nil
		}
		cmd := m.Append(msg.Text)
		return m, cmd
	case SectionMsg:
		if msg.ID != m.opts.ID {
			return m, nil
		}
		cmd := m.Section(msg.Title)
		return m, cmd
	case CloseMsg:
		if msg.ID != m.opts.ID {
			return m, nil
		}
		cmd := m.Close()
		return m, cmd
	}
	wasPlaying := m.in.Playing()
	next, cmd := m.in.Update(msg)
	m.in = next.(tui.Model)
	if wasPlaying && !m.in.Playing() {
		m.in.Flush()
	}
	return m, tea.Batch(cmd, m.reports())
}

// reports are the messages for what changed since the last Update.
func (m *Model) reports() tea.Cmd {
	var cmds []tea.Cmd
	id := m.opts.ID
	if p := m.out.saved; p != nil {
		m.out.saved = nil
		cmds = append(cmds, func() tea.Msg { return PositionMsg{ID: id, Pos: p.Pos, WPM: p.WPM} })
	}
	if h := m.in.HeadingIndex(); h != m.heading {
		m.heading = h
		cur, _ := m.Heading()
		cmds = append(cmds, func() tea.Msg { return HeadingMsg{ID: id, Heading: cur} })
	}
	return tea.Batch(cmds...)
}

// SetSize is the pane's size in cells.
func (m *Model) SetSize(w, h int) {
	next, _ := m.in.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m.in = next.(tui.Model)
}

// Focus gives the reader the keys.
func (m *Model) Focus() { m.focused = true }

// Blur takes the keys away, pauses the reader and saves the place. The command
// it returns always reports the position, even when it did not move.
func (m *Model) Blur() tea.Cmd {
	m.focused = false
	m.in = m.in.Pause()
	m.in.Flush()
	m.out.saved = nil
	id, p := m.opts.ID, Position{m.in.Pos(), m.in.WPM()}
	return tea.Batch(m.reports(), func() tea.Msg { return PositionMsg{ID: id, Pos: p.Pos, WPM: p.WPM} })
}

// Focused reports whether the reader has the keys.
func (m Model) Focused() bool { return m.focused }

// Pos is the position of the word shown.
func (m Model) Pos() int { return m.in.Pos() }

// Seek restores a position, clamped to the document.
func (m *Model) Seek(pos int) tea.Cmd {
	m.in = m.in.Seek(pos)
	return m.reports()
}

// Heading is the section the reader is in; false before the first heading.
func (m Model) Heading() (Heading, bool) {
	i := m.in.HeadingIndex()
	h, ok := m.doc.Heading(i)
	if !ok {
		return Heading{Index: -1, Parent: -1}, false
	}
	return Heading{Index: i, Level: h.Level, Title: h.Title, Parent: h.Parent}, true
}

// Needs is what the host's View must ask the terminal for.
func (m Model) Needs() Needs { return Needs{Mouse: m.opts.Mouse, KeyRelease: m.opts.KeyRelease} }

// View is the pane's text with the terminal settings it needs. It never asks
// for the alternate screen: that is the host's.
func (m Model) View() tea.View {
	v := tea.NewView(m.in.Render())
	if m.opts.Mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	if m.opts.KeyRelease {
		v.KeyboardEnhancements = tui.KeyboardEnhancements()
	}
	return v
}

// Render is the pane's text: exactly the pane's height in lines, none wider
// than its width.
func (m Model) Render() string { return m.in.Render() }
