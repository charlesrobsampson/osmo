package tui

import (
	"context"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/block/caps"
	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/keys/hold"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/state"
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

	// Title is what is being read: a file name, or stdin for piped text. It is
	// shown on the first row unless TitleMode or the preset hides it.
	Title     string
	TitleMode TitleMode

	// Clock times the hold keys; nil is the real clock.
	Clock timing.Clock

	// Save is told the position and speed when they changed, every SaveEvery
	// and on quit. nil turns saving off. A save that returns an error is tried
	// again at the next tick and on quit, even if nothing moved.
	Save func(pos, wpm int) error

	// Jump is told where the reader was and where it went after a large jump:
	// a section, a percent, the top or the bottom. nil ignores them.
	Jump func(from, to int)

	// Path is the absolute path of the document, to tell a capital mark in this
	// document from one in another. Empty when the document has no file.
	Path string

	// Marks are the document's saved marks and jump trail, and SaveMarks stores
	// them when they changed (with Save's retry rule). nil keeps none.
	Marks     state.Marks
	SaveMarks func(state.Marks) error

	// Globals lists the capital marks and SetGlobal sets one at a position of
	// this document. nil turns capital marks off.
	Globals   func() map[rune]state.Global
	SetGlobal func(r rune, pos int) error

	// OpenDoc is asked to continue reading the document at path from pos, for
	// a capital mark in another document. The model has already saved its own
	// state. An error, such as a document that is gone, leaves the reader where
	// it is and is shown as a message. nil means the host cannot open anything.
	OpenDoc func(path string, pos int) (tea.Cmd, error)

	// Copy puts text on the clipboard. nil turns copying off.
	Copy func(text string) error

	// Long is how a long token is shown (ticker by default), and LongLen the
	// width in cells over which a token is long; zero is DefaultLongLen.
	Long    Long
	LongLen int

	// ImageDir is what an image's relative path is read from, normally the
	// document's directory; empty for a document with no file.
	ImageDir string

	// Caps says whether the terminal draws images, and ImageOpener opens a file
	// in the system viewer when it does not (nil when there is none). With
	// neither, an image shows as its alt text and path.
	Caps        caps.Caps
	ImageOpener block.Opener

	// Mouse asks the terminal to report clicks and the wheel. A terminal that
	// reports them selects text with Shift held.
	Mouse bool

	// ClickPlay lets a click on the reader play and pause. Clicks on the tree
	// and the wheel work whenever Mouse is on.
	ClickPlay bool

	// SaveEvery is the time between saves; zero is 30 seconds.
	SaveEvery time.Duration
}

// DefaultSaveEvery is the time between saves when Options.SaveEvery is zero.
const DefaultSaveEvery = 30 * time.Second

// saveTickMsg is the save timer firing.
type saveTickMsg struct{}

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

	keymap   keys.Keymap
	matcher  *keys.Matcher
	clock    timing.Clock
	hold     *hold.Hold
	protocol bool      // the terminal reports key release: hold uses it
	holdGen  int       // which hold loop a tick belongs to
	nextStep time.Time // when the hold loop reads its next word

	ext map[string]any // state of features that add no field here, see setExt

	treeOpen  bool
	treeFocus bool       // the tree has the keys; a tree a preset shows does not
	tree      list       // the tree pane's list
	treeItems []listItem // its items, from the document's headings or paragraphs
	treeCur   int        // item last synced to, so a section change is noticed

	presetAt int  // index in layout.Presets
	stats    bool // the stats pane, or the slot holding the tabs, is shown
	keysOpen bool // the keys row is shown
	slotTab  int  // tab of the stats slot that is open

	mode   readMode
	peek   peek // the context view, when open
	search searchState
	marks  *markState

	lastSaved *[2]int // position and speed last handed to Options.Save
}

// New makes a model paused at the engine's position. A nil document is an empty one.
func New(d *doc.Document, e *timing.Engine, opts Options) Model {
	if d == nil {
		d = &doc.Document{}
	}
	m := Model{doc: d, engine: e, opts: opts, clock: opts.Clock, marks: &markState{data: opts.Marks, saved: true}}
	m.setPreset(layout.PresetIndex(layout.DefaultPreset))
	m.treeItems = treeItems(d)
	m.tree = newList(m.treeItems)
	m.treeCur = -2
	m.syncTree()
	m.lastSaved = &[2]int{e.Pos(), e.Config().WPM}
	if m.clock == nil {
		m.clock = timing.RealClock{}
	}
	return m.WithKeymap(keys.Home())
}

// Playing reports whether the reader is advancing.
func (m Model) Playing() bool { return m.playing }

// Init starts the save timer, if there is something to save to. The reader
// itself starts paused.
func (m Model) Init() tea.Cmd {
	if m.opts.Save == nil && m.opts.SaveMarks == nil {
		return nil
	}
	return m.saveTick()
}

func (m Model) saveTick() tea.Cmd {
	every := m.opts.SaveEvery
	if every <= 0 {
		every = DefaultSaveEvery
	}
	return tea.Tick(every, func(time.Time) tea.Msg { return saveTickMsg{} })
}

// save hands the position and speed to Options.Save when they changed since
// the last time, so an untouched document is never written.
func (m Model) save() {
	m.saveMarks()
	if m.opts.Save == nil {
		return
	}
	cur := [2]int{m.engine.Pos(), m.engine.Config().WPM}
	if cur == *m.lastSaved {
		return
	}
	if m.opts.Save(cur[0], cur[1]) == nil {
		*m.lastSaved = cur
	}
}

// Update handles keys, resizes and the engine's word advances.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.update(msg)
	if nm, ok := next.(Model); ok {
		for _, f := range features {
			if f.sync != nil {
				nm = f.sync(nm)
			}
		}
		nm, draw := nm.syncImage()
		if draw != nil {
			cmd = tea.Batch(cmd, draw)
		}
		return nm, cmd
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseMsg:
		return m.mouse(msg)
	case tea.PasteMsg:
		if m.search.prompting {
			m.setQuery(m.search.query + strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(msg.Content))
		}
	case tea.KeyReleaseMsg:
		return m.keyRelease(msg)
	case tea.KeyboardEnhancementsMsg:
		if msg.SupportsEventTypes() && !m.protocol {
			m.protocol = true
			m.endHold()
			m.newHold()
		}
	case imageLoadedMsg:
		return m.imageLoaded(msg)
	case imageViewedMsg:
		return m.imageViewed(msg), nil
	case copiedMsg:
		return m.copied(msg), nil
	case saveTickMsg:
		m.save()
		return m, m.saveTick()
	case holdTickMsg:
		return m.holdTick(msg)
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
