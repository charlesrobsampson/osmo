package tui

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
	"github.com/charlesrobsampson/osmo/internal/timing"
)

// BlockMode is what the reader does when it comes to a block.
type BlockMode int

const (
	BlockPause BlockMode = iota // stop before the block, which space or enter opens
	BlockSkip                   // pass it without a sign
	blockModes
)

var blockModeNames = [blockModes]string{"pause", "skip"}

func (b BlockMode) String() string { return blockModeNames[b] }

// ParseBlockMode reads the name of a BlockMode as String gives it.
func ParseBlockMode(s string) (BlockMode, error) {
	for b, name := range blockModeNames {
		if s == name {
			return BlockMode(b), nil
		}
	}
	return 0, fmt.Errorf("block mode %q is not one of pause, skip", s)
}

// BlockSettings is the mode of each kind of block; a kind left out pauses.
type BlockSettings map[doc.BlockKind]BlockMode

// WithBlocks returns the model using the given modes.
func (m Model) WithBlocks(s BlockSettings) Model {
	st := ext[blockState](m, blockExt)
	st.modes = maps.Clone(s)
	setExt(&m, blockExt, st)
	return m
}

const blockExt = "block"

// blockState is the reader's place among the document's blocks. passed is how
// many blocks, in document order, are behind it. It cannot be worked out from
// the position alone: a block that sits before the word being read may or may
// not have been resumed past yet.
type blockState struct {
	passed int
	open   bool // a block's source is showing
	openAt int  // the index of that block; the one behind the reader when b reopened it
	scroll int  // first source line shown
	col    int  // first column (table) or cell (code) shown
	at     int  // the position last synced to, to tell a move back
	modes  BlockSettings
	image  imageState // the image block being shown, see image.go
}

// inlineBlocks says the mode draws blocks in the text and stops at them; pivot
// and ticker show a placeholder and carry on.
func (m Model) inlineBlocks() bool { return m.mode == modePage || m.mode == modeScroll }

// blockStop is the block the reader is at: the first one not yet passed, when
// it sits before the word at the position. The inline modes stop playback there.
func (m Model) blockStop() (doc.Block, bool) {
	st := ext[blockState](m, blockExt)
	if b, ok := m.doc.Block(st.passed); ok && b.Pos == m.engine.Pos() {
		return b, true
	}
	return doc.Block{}, false
}

// lastPassed is the index of the nearest block behind the reader that is drawn
// or shown, so b can open it after the placeholder has gone by.
func (m Model) lastPassed() (int, bool) {
	st := ext[blockState](m, blockExt)
	for i := st.passed - 1; i >= 0; i-- {
		if b, _ := m.doc.Block(i); st.modes[b.Kind] != BlockSkip {
			return i, true
		}
	}
	return 0, false
}

// otherViewOpen says another feature has the keyboard or the reader's area. A
// focused tree has only its own keys, so the marker still shows beside it.
func (m Model) otherViewOpen() bool {
	return slices.ContainsFunc(features, func(f feature) bool {
		return f.name != blockExt && f.name != "tree" && f.modal != nil && f.modal(m)
	})
}

// syncBlocks works out which blocks are behind the position after any change
// to it, so jumps, searches and a resumed session need no code of their own. A
// jump over a block passes it silently; a block at the position keeps its
// state unless the reader came back to it. Reaching a block while playing stops the reader.
func (m Model) syncBlocks() Model {
	st := ext[blockState](m, blockExt)
	was := st
	blocks, pos := m.doc, m.engine.Pos()
	at := func(i int) doc.Block { b, _ := blocks.Block(i); return b }
	for st.passed > 0 && (at(st.passed-1).Pos > pos || pos < st.at && at(st.passed-1).Pos == pos) {
		st.passed--
	}
	for st.passed < blocks.BlockCount() && (at(st.passed).Pos < pos ||
		at(st.passed).Pos == pos && st.modes[at(st.passed).Kind] == BlockSkip) {
		st.passed++
	}
	stopped := st.passed < blocks.BlockCount() && at(st.passed).Pos == pos
	if st.open && st.openAt == st.passed && !stopped {
		st.open = false
	}
	if stopped && m.playing && m.inlineBlocks() {
		m.stop()
	}
	st.at = pos
	if st.passed != was.passed || st.open != was.open || st.at != was.at {
		setExt(&m, blockExt, st)
	}
	return m
}

// left is what engine.Remaining says with the blocks that will not be stopped
// at or have been passed taken out, so the time is the words plus one estimate
// for each block still to come.
func (m Model) left(pos int) timing.Left {
	l := m.engine.Remaining(pos)
	st := ext[blockState](m, blockExt)
	at := func(i int) doc.Block { b, _ := m.doc.Block(i); return b }
	n := m.doc.BlockCount()
	pending := 0
	for i := max(sort.Search(n, func(i int) bool { return at(i).Pos >= pos }), st.passed); i < n; i++ {
		if st.modes[at(i).Kind] == BlockPause {
			pending++
		}
	}
	l.Time += time.Duration(pending-l.Blocks) * m.engine.Config().BlockEstimate
	l.Blocks = pending
	return l
}

// blockLabel names a block with what can be told from its source: the size of a
// table, the language and length of code, the language of a diagram.
func (m Model) blockLabel(b doc.Block) string {
	parts := []string{string(b.Kind)}
	times := "x"
	if m.opts.Color {
		times = "×"
	}
	lines := blockLines(b)
	switch b.Kind {
	case doc.BlockTable:
		header := strings.Trim(strings.TrimSpace(lines[0]), "|")
		cols := strings.Count(header, "|") - strings.Count(header, `\|`) + 1
		parts = append(parts, fmt.Sprintf("%d%s%d", cols, times, max(len(lines)-2, 0)))
	case doc.BlockCode:
		if b.Lang != "" {
			parts = append(parts, b.Lang)
		}
		parts = append(parts, fmt.Sprintf("%d line", len(lines)))
		if len(lines) != 1 {
			parts[len(parts)-1] += "s"
		}
	case doc.BlockDiagram:
		parts = append(parts, b.Lang)
	}
	if m.opts.Color {
		return "▣ " + strings.Join(parts, " ")
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// blockPlaceholder is what the streaming modes show in place of a block.
func (m Model) blockPlaceholder(b doc.Block) string {
	dot := " - "
	if m.opts.Color {
		dot = " · "
	}
	parts := []string{string(b.Kind)}
	lines := blockLines(b)
	switch b.Kind {
	case doc.BlockTable:
		parts = append(parts, plural(max(len(lines)-2, 0), "row"))
	case doc.BlockCode:
		if b.Lang != "" {
			parts = append(parts, b.Lang)
		}
		parts = append(parts, plural(len(lines), "line"))
	}
	return "[" + strings.Join(parts, dot) + dot + "b to view]"
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// blockLines is the source of a block a line each, tabs spread to spaces.
func blockLines(b doc.Block) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimRight(b.Raw, "\r\n"), "\t", "    "), "\n")
}

// blockStyle colors a class of a rendered block; false leaves it as it is.
func (t Theme) blockStyle(c block.Class) (lipgloss.Style, bool) {
	switch c {
	case block.Keyword:
		return fg(t.Keyword), true
	case block.String:
		return fg(t.String), true
	case block.Number:
		return fg(t.Number), true
	case block.Comment, block.Dim:
		return fg(t.Comment), true
	case block.Header:
		return lipgloss.NewStyle().Bold(true), true
	}
	return lipgloss.Style{}, false
}

// blockBody draws the open block's source in rows lines, width cells wide, and
// says how far it can scroll. A table and code get a grid and a gutter; other
// blocks show their source lines.
func (m Model) blockBody(b doc.Block, rows, width int) ([]string, block.Max) {
	st := ext[blockState](m, blockExt)
	return m.blockDraw(b, block.View{Width: width, Height: rows, Row: st.scroll, Col: st.col, Unicode: m.opts.Color}, false)
}

// blockDraw draws b in the view. padded fills each row to the view's width.
// Max says how far it can scroll, so a block that does not fit has a Row or Col.
func (m Model) blockDraw(b doc.Block, view block.View, padded bool) ([]string, block.Max) {
	view.Width, view.Height = max(view.Width, 0), max(view.Height, 0) // a tiny pane leaves the block negative rows
	var drawn []block.Line
	var limit block.Max
	switch b.Kind {
	case doc.BlockTable:
		drawn, limit = block.ParseTable(b.Raw).Lines(view)
	case doc.BlockCode:
		drawn, limit = block.Code(block.Highlight(b.Raw, b.Lang), view)
	default:
		lines := blockLines(b)
		limit.Row = max(len(lines)-view.Height, 0)
		for _, line := range lines[min(view.Row, limit.Row):] {
			limit.Col = max(limit.Col, cellWidth(line)-view.Width)
			drawn = append(drawn, block.Line{{Text: cond.Truncate(line, view.Width, ellipsis)}})
		}
	}
	out := make([]string, 0, len(drawn))
	for _, line := range drawn[:min(len(drawn), view.Height)] {
		var sb strings.Builder
		for _, span := range line {
			if style, ok := m.opts.Theme.blockStyle(span.Class); ok && m.opts.Color {
				sb.WriteString(style.Render(span.Text))
			} else {
				sb.WriteString(span.Text)
			}
		}
		if padded {
			sb.WriteString(strings.Repeat(" ", max(view.Width-cellWidth(line.String()), 0)))
		}
		out = append(out, sb.String())
	}
	return out, limit
}

// inlineBlock is the rows page and scroll draw a block in, at most rows of them,
// width cells each. A block that does not fit ends with a row saying so: what
// fits is shown, table cells cut and never wrapped, and b opens the whole.
func (m Model) inlineBlock(b doc.Block, rows, width int) []string {
	if rows <= 0 {
		return nil
	}
	if b.Kind == doc.BlockImage {
		label := cond.Truncate(m.blockPlaceholder(b), width, ellipsis)
		return []string{label + strings.Repeat(" ", width-cellWidth(label))}
	}
	out, limit := m.blockDraw(b, block.View{Width: width, Height: rows, Unicode: m.opts.Color, NoWrap: true}, true)
	if limit.Row > 0 || limit.Col > 0 || limit.Cut {
		more := "… b to view"
		if !m.opts.Color {
			more = "... b to view"
		}
		out = append(out[:min(len(out), rows-1)], cond.Truncate(more, width, ellipsis))
	}
	return out
}

// blockRows is the reader's area at a block in the streaming modes: the
// placeholder on the word row, or when the block is open its label and as much
// of it as fits.
func (m Model) blockRows(b doc.Block, rows, width int) []string {
	out := make([]string, max(rows, 0))
	label := m.blockLabel(b)
	if rows <= 0 {
		return out
	}
	st := ext[blockState](m, blockExt)
	if !st.open {
		out[wordRow(rows)] = centered(m.blockPlaceholder(b), width)
		return out
	}
	hint := sep + "space resumes" + sep + "enter next word" + sep + "esc closes"
	if b.Kind == doc.BlockImage {
		out[0] = cond.Truncate(label+hint, width, ellipsis)
		return m.imageRows(out, width)
	}
	top := blockTop(b)
	if top == 2 {
		out[1] = cond.Truncate("not drawn, it needs "+diagramTools[b.Lang]+"; this is the source", width, ellipsis)
	}
	body, limit := m.blockBody(b, rows-top, width)
	if (limit.Row > 0 || limit.Col > 0) && (b.Kind == doc.BlockTable || b.Kind == doc.BlockCode) {
		hint = sep + "hjkl scroll" + hint // first: the narrowest screens cut the end
	}
	out[0] = cond.Truncate(label+hint, width, ellipsis)
	copy(out[top:], body)
	return out
}

// blockTop is the first row of an open block's source: a diagram has a row for
// the note that it is not drawn.
func blockTop(b doc.Block) int {
	if b.Kind == doc.BlockDiagram {
		return 2
	}
	return 1
}

// diagramTools are what would draw a diagram; osmo draws none of them itself.
var diagramTools = map[string]string{"mermaid": "mmdc", "plantuml": "plantuml", "dot": "graphviz"}

func centered(s string, width int) string {
	s = cond.Truncate(s, width, ellipsis)
	return strings.Repeat(" ", (width-cellWidth(s))/2) + s
}

// readerSize is the rows and width the layout gives the reader, which is less
// than the screen while a side pane is open.
func (m Model) readerSize() (rows, width int) {
	for _, p := range m.place(m.paused()) {
		if p.Slot == layout.SlotReader {
			return p.Rect.H, p.Rect.W
		}
	}
	return m.paneRows(), m.width
}

// blockKey reads the keys that open, close and leave a block. The keymap would
// take space for play, so it is read here first. In the streaming modes space
// is left to the keymap: it plays on, past the placeholder.
func (m Model) blockKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	st := ext[blockState](m, blockExt)
	name := keyName(msg)
	act := m.keymap[name]
	view := act == keys.BlockView
	b, atStop := m.blockStop()
	idx, ok := st.passed, atStop
	switch {
	case st.open:
		b, ok = m.doc.Block(st.openAt)
		idx = st.openAt
	case !atStop && view:
		idx, ok = m.lastPassed()
		b, _ = m.doc.Block(idx)
	}
	if !ok || m.otherViewOpen() {
		return m, nil, false
	}
	treeKeys := m.treeShown()
	play, step := name == "space", name == "enter" && !treeKeys
	// A table moves a column at a time so none is left half hidden at the edge.
	sideways, colStep := b.Kind == doc.BlockTable || b.Kind == doc.BlockCode, 8
	if b.Kind == doc.BlockTable {
		colStep = 1
	}
	switch {
	case !st.open && (view || step && !m.inlineBlocks()):
		st.open, st.openAt, st.scroll, st.col = true, idx, 0, 0
		m.treeFocus = false
		m.stop()
		if b.Kind == doc.BlockImage {
			st.image = imageState{stage: imageLoading, at: idx}
			setExt(&m, blockExt, st)
			return m, m.loadImage(b, idx), true
		}
	case !st.open && atStop && m.inlineBlocks() && (play || step):
		st.passed++
		setExt(&m, blockExt, st)
		m.endHold()
		if step {
			return m, nil, true
		}
		next, cmd := m.togglePlay()
		return next, cmd, true
	case st.open && (play || step):
		st.open = false
		if idx == st.passed {
			st.passed++
		}
		setExt(&m, blockExt, st)
		m.endHold()
		if step {
			return m, nil, true
		}
		next, cmd := m.togglePlay()
		return next, cmd, true
	case st.open && name == "esc":
		st.open = false
	case st.open && (act == keys.HoldForward || act == keys.HoldBack || sideways && (act == keys.SentenceNext || act == keys.SentencePrev)):
		rows, cols := m.readerSize()
		_, limit := m.blockBody(b, rows-blockTop(b), cols)
		switch act {
		case keys.HoldForward:
			st.scroll++
		case keys.HoldBack:
			st.scroll--
		case keys.SentenceNext:
			st.col += colStep
		case keys.SentencePrev:
			st.col -= colStep
		}
		st.scroll, st.col = min(max(st.scroll, 0), limit.Row), min(max(st.col, 0), limit.Col)
	default:
		return m, nil, false
	}
	setExt(&m, blockExt, st)
	return m, nil, true
}

func init() {
	register(feature{name: blockExt,
		actions: map[keys.Action]func(*Model) tea.Cmd{keys.BlockView: func(*Model) tea.Cmd { return nil }}, // read by key, which sees the block
		key:     func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) { return m.blockKey(msg) },
		modal:   func(m Model) bool { return ext[blockState](m, blockExt).open },
		body: func(m Model, rows, width int) ([]string, bool) {
			st := ext[blockState](m, blockExt)
			b, ok := m.blockStop()
			if st.open {
				b, ok = m.doc.Block(st.openAt)
			}
			if !ok || m.otherViewOpen() || !st.open && m.inlineBlocks() {
				return nil, false
			}
			return m.blockRows(b, rows, width), true
		},
		sync: Model.syncBlocks,
	})
}
