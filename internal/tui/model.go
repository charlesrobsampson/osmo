package tui

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/doc"
	edittea "github.com/charlesrobsampson/osmo/edit/tea"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/keys/hold"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// saveTickMsg is the save timer firing.
type saveTickMsg struct{ owner *timing.Engine }

// advanceMsg is the result of one wait for the next word. gen says which play
// it belongs to, so the answer to a play that was paused or replaced is ignored.
type advanceMsg struct {
	owner *timing.Engine // the model that asked: a host hands every message to every model
	gen   int
	grows int
	pos   int
	done  bool
	err   error
}

// Model is the reader screen. The reading position lives in the timing engine
// and nowhere else, so nothing the model does on resize can move it.
type Model struct {
	doc    *doc.Document
	engine *timing.Engine
	opts   Options

	width, height int
	playing       bool
	atHead        bool // playing, and every word that exists was shown: waiting for more
	grows         int  // snapshots taken in so far; a wait that began before the last one may have missed words
	headGrows     int  // grows when the wait for more words began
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
	treeFocus bool         // the tree has the keys; a tree a preset shows does not
	tree      list         // the tree pane's list
	treeItems []listItem   // its items, from the document's headings or paragraphs
	treeCur   int          // item last synced to, so a section change is noticed
	treeSeen  int          // item last checked for being inside a collapsed section
	treeRows  []int        // the item each row of the tree stands for: collapsed sections hide theirs
	folds     map[int]bool // the headings whose sections the tree shows collapsed

	treeLabelCells int // cells of the longest item, for the column's width

	presetAt int  // index in layout.Presets
	stats    bool // the stats pane, or the slot holding the tabs, is shown
	keysOpen bool // the keys row is shown
	slotTab  int  // tab of the stats slot that is open

	arrange   layout.Arrangement // panes moved and resized since the preset was chosen
	paneFocus layout.Slot        // the pane focused while the tree does not have the keys; 0 is the reader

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
	if opts.Theme == (Theme{}) {
		opts.Theme = DefaultTheme()
	}
	m := Model{doc: d, engine: e, opts: opts, clock: opts.Clock, marks: &markState{data: opts.Marks, saved: true}}
	preset := layout.PresetIndex(opts.Preset)
	if preset < 0 {
		preset = layout.PresetIndex(layout.DefaultPreset)
	}
	m.setPreset(preset)
	if opts.Arrangement != nil {
		m.arrange = opts.Arrangement.Clone()
	}
	if opts.Layout != "" {
		m.chooseLayout(opts.Layout, Screen{opts.Preset, opts.Panes, opts.Arrangement})
	}
	m.mode = readMode(max(slices.Index(modeNames[:], opts.Mode), 0))
	if m.clock == nil {
		m.clock = timing.RealClock{}
	}
	m.treeItems = treeItems(d)
	m.tree = newList(nil)
	m.treeCur, m.treeSeen = -2, -2
	m.folds = foldsAt(d, opts.Marks.Folds)
	m.rebuildTree()
	if opts.Conversation != nil {
		m = m.following(opts.Conversation, opts.Conversation.TurnCount())
	}
	m.syncTree()
	m.lastSaved = &[2]int{e.Pos(), e.Config().WPM}
	m.markSaved(SaveParts{Layout: true, Settings: true})
	if opts.Blocks != nil {
		m = m.WithBlocks(opts.Blocks)
	}
	km := opts.Keymap
	if km == nil {
		km = keys.Home()
	}
	m = m.WithKeymap(km)
	if opts.Session != nil {
		m = m.WithSession(*opts.Session)
	}
	return m
}

// Playing reports whether the reader is advancing.
func (m Model) Playing() bool { return m.playing }

// Init starts the save timer, if there is something to save to. The reader
// itself starts paused.
func (m Model) Init() tea.Cmd {
	save := m.saveTick()
	if m.opts.Save == nil && m.opts.SaveMarks == nil {
		save = nil
	}
	var seed tea.Cmd
	if m.opts.Seed != "" && m.opts.Reply != nil {
		seed = m.sendReply(m.opts.Seed)
	}
	return tea.Batch(save, m.waitFeed(), m.waitAgent(), m.labelTick(), seed)
}

func (m Model) saveTick() tea.Cmd {
	every := m.opts.SaveEvery
	if every <= 0 {
		every = DefaultSaveEvery
	}
	owner := m.engine
	return tea.Tick(every, func(time.Time) tea.Msg { return saveTickMsg{owner} })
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
		if nm.atHead && (nm.grows != nm.headGrows || nm.engine.Pos()+1 < nm.doc.WordCount() || !nm.doc.Open()) {
			nm.atHead = false // a jump back, or words that came: no wait is running to carry on
			cmd = tea.Batch(cmd, nm.wait())
		}
		return nm, cmd
	}
	return next, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if owner, stamped := ownerOf(msg); stamped && owner != nil && owner != m.engine {
		return m, nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.quitKey(msg)
	case tea.MouseMsg:
		return m.mouse(msg)
	case tea.PasteMsg:
		text := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(msg.Content)
		if c := ext[cmdState](m, cmdExt); c.open {
			c.line += text
			setExt(&m, cmdExt, c)
		} else if a := ext[agentState](m, agentExt); a.prompting {
			a.line += text
			setExt(&m, agentExt, a)
		} else if m.search.prompting {
			m.setQuery(m.search.query + text)
		}
	case tea.KeyReleaseMsg:
		return m.keyRelease(msg)
	case tea.KeyboardEnhancementsMsg:
		if msg.SupportsEventTypes() && !m.protocol {
			m.protocol = true
			m.endHold()
			m.newHold()
		}
	case FollowMsg:
		return m.followed(msg)
	case imageLoadedMsg:
		return m.imageLoaded(msg)
	case imageViewedMsg:
		return m.imageViewed(msg), nil
	case copiedMsg:
		return m.copied(msg), nil
	case edittea.DoneMsg:
		return m.editorDone(msg)
	case repliedMsg:
		return m.replied(msg), nil
	case agentUpdateMsg:
		return m.agentUpdated(msg)
	case agentDoneMsg:
		return m.agentDone(msg), nil
	case GrowMsg:
		return m.grown(msg)
	case labeledMsg:
		return m.labeled(msg), nil
	case labelTickMsg:
		return m.dueLabels()
	case saveTickMsg:
		m.save()
		return m, m.saveTick()
	case holdTickMsg:
		return m.holdTick(msg)
	case advanceMsg:
		if !m.playing || msg.gen != m.gen {
			return m, nil
		}
		if errors.Is(msg.err, timing.ErrAtHead) {
			if msg.grows != m.grows || m.engine.Pos()+1 < m.doc.WordCount() || !m.doc.Open() {
				return m, m.wait() // the words came while the answer was on its way
			}
			m.atHead, m.headGrows = true, m.grows
			return m, nil
		}
		if msg.err != nil || msg.done {
			m.stop()
			return m, nil
		}
		cmd := m.next()
		return m, cmd
	case blockBeatMsg:
		if !m.playing || msg.gen != m.gen {
			return m, nil
		}
		st := ext[blockState](m, blockExt)
		st.passed++
		setExt(&m, blockExt, st)
		cmd := m.wait()
		return m, cmd
	}
	return m, nil
}

// stop pauses. Cancelling the wait lets the engine keep the share of the word's
// delay not yet spent, so resuming does not start the word over.
func (m *Model) stop() {
	m.playing = false
	m.atHead = false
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
	gen, grows, e := m.gen, m.grows, m.engine
	return func() tea.Msg {
		pos, done, err := e.Next(ctx)
		return advanceMsg{owner: e, gen: gen, grows: grows, pos: pos, done: done, err: err}
	}
}

// blockBeatMsg ends the beat a placeholder is shown for.
type blockBeatMsg struct {
	owner *timing.Engine
	gen   int
}

// next is the wait for the next word. When the pivot or ticker is at a block
// it first shows the placeholder for a beat, one word's time, and carries on.
func (m *Model) next() tea.Cmd {
	*m = m.syncBlocks()
	if !m.playing {
		return nil // an inline mode stopped at the block
	}
	if _, at := m.blockStop(); !at || m.inlineBlocks() {
		return m.wait()
	}
	m.gen++
	gen, e, clock, beat := m.gen, m.engine, m.clock, m.engine.Delay(m.engine.Pos())
	return func() tea.Msg {
		t := clock.NewTimer(beat)
		<-t.C()
		return blockBeatMsg{owner: e, gen: gen}
	}
}

// headingAt is the title of the last heading at or before pos, or "" if none.
func (m Model) headingAt(pos int) string {
	i := m.headingAfter(pos)
	if i == 0 {
		return ""
	}
	return m.heading(i - 1).Title
}

// heading is heading i, or the zero heading when there is none.
func (m Model) heading(i int) doc.Heading {
	h, _ := m.doc.Heading(i)
	return h
}

// headingAfter is the index of the first heading that starts past pos, so the one
// before it is the heading at or before pos.
func (m Model) headingAfter(pos int) int {
	return sort.Search(m.doc.HeadingCount(), func(i int) bool { return m.heading(i).Pos > pos })
}

// ownerOf is the model a message of this package's own commands was made for.
func ownerOf(msg tea.Msg) (*timing.Engine, bool) {
	switch msg := msg.(type) {
	case advanceMsg:
		return msg.owner, true
	case holdTickMsg:
		return msg.owner, true
	case blockBeatMsg:
		return msg.owner, true
	case saveTickMsg:
		return msg.owner, true
	case labeledMsg:
		return msg.owner, true
	case labelTickMsg:
		return msg.owner, true
	case copiedMsg:
		return msg.owner, true
	case imageLoadedMsg:
		return msg.owner, true
	case imageViewedMsg:
		return msg.owner, true
	}
	return nil, false
}
