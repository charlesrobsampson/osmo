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

	"github.com/charlesrobsampson/osmo/internal/block"
	"github.com/charlesrobsampson/osmo/internal/doc"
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
	open   bool // the block's source is showing
	scroll int  // first source line shown
	col    int  // first column (table) or cell (code) shown
	at     int  // the position last synced to, to tell a move back
	modes  BlockSettings
	image  imageState // the image block being shown, see image.go
}

// blockStop is the block the reader is stopped on: the first one not yet
// passed, when it sits before the word at the position.
func (m Model) blockStop() (doc.Block, bool) {
	st := ext[blockState](m, blockExt)
	if st.passed < len(m.doc.Blocks) && m.doc.Blocks[st.passed].Pos == m.engine.Pos() {
		return m.doc.Blocks[st.passed], true
	}
	return doc.Block{}, false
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
	blocks, pos := m.doc.Blocks, m.engine.Pos()
	for st.passed > 0 && (blocks[st.passed-1].Pos > pos || pos < st.at && blocks[st.passed-1].Pos == pos) {
		st.passed--
	}
	for st.passed < len(blocks) && (blocks[st.passed].Pos < pos ||
		blocks[st.passed].Pos == pos && st.modes[blocks[st.passed].Kind] == BlockSkip) {
		st.passed++
	}
	stopped := st.passed < len(blocks) && blocks[st.passed].Pos == pos
	if !stopped {
		st.open = false
	}
	if stopped && m.playing {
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
	blocks := m.doc.Blocks
	pending := 0
	for i := max(sort.Search(len(blocks), func(i int) bool { return blocks[i].Pos >= pos }), st.passed); i < len(blocks); i++ {
		if st.modes[blocks[i].Kind] == BlockPause {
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
		parts = append(parts, fmt.Sprintf("%d%s%d", cols, times, max(len(lines)-1, 1)))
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

// blockLines is the source of a block a line each, tabs spread to spaces.
func blockLines(b doc.Block) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimRight(b.Raw, "\r\n"), "\t", "    "), "\n")
}

// blockStyle colors a class of a rendered block; false leaves it as it is.
func blockStyle(c block.Class) (lipgloss.Style, bool) {
	switch c {
	case block.Keyword:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("5")), true
	case block.String:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("2")), true
	case block.Number:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("6")), true
	case block.Comment, block.Dim:
		return lipgloss.NewStyle().Faint(true), true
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
	view := block.View{Width: width, Height: rows, Row: st.scroll, Col: st.col, Unicode: m.opts.Color}
	var drawn []block.Line
	var limit block.Max
	switch b.Kind {
	case doc.BlockTable:
		drawn, limit = block.ParseTable(b.Raw).Lines(view)
	case doc.BlockCode:
		drawn, limit = block.Code(block.Highlight(b.Raw, b.Lang), view)
	default:
		lines := blockLines(b)
		limit.Row = max(len(lines)-rows, 0)
		for _, line := range lines[min(st.scroll, limit.Row):] {
			drawn = append(drawn, block.Line{{Text: cond.Truncate(line, width, ellipsis)}})
		}
	}
	out := make([]string, 0, len(drawn))
	for _, line := range drawn[:min(len(drawn), max(rows, 0))] {
		var sb strings.Builder
		for _, span := range line {
			if style, ok := blockStyle(span.Class); ok && m.opts.Color {
				sb.WriteString(style.Render(span.Text))
			} else {
				sb.WriteString(span.Text)
			}
		}
		out = append(out, sb.String())
	}
	return out, limit
}

// blockRows is the reader's area while stopped on a block: the marker on the
// word row, or when the block is open its label and as much of it as fits.
func (m Model) blockRows(b doc.Block, rows, width int) []string {
	out := make([]string, max(rows, 0))
	label := m.blockLabel(b)
	if rows <= 0 {
		return out
	}
	st := ext[blockState](m, blockExt)
	if !st.open {
		out[wordRow(rows)] = centered(label, width)
		opens := "space or enter opens it"
		if m.treeShown() {
			opens = "space opens it" // enter belongs to the tree while it has the keys
		}
		if at := wordRow(rows) + 2; at < rows {
			out[at] = centered(opens, width)
		}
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
// take space for play, so it is read here first.
func (m Model) blockKey(msg tea.KeyPressMsg) (Model, tea.Cmd, bool) {
	b, ok := m.blockStop()
	if !ok || m.otherViewOpen() {
		return m, nil, false
	}
	st := ext[blockState](m, blockExt)
	name := keyName(msg)
	treeKeys := m.treeShown()
	play, step := name == "space", name == "enter" && !treeKeys
	act := m.keymap[name]
	// A table moves a column at a time so none is left half hidden at the edge.
	sideways, colStep := b.Kind == doc.BlockTable || b.Kind == doc.BlockCode, 8
	if b.Kind == doc.BlockTable {
		colStep = 1
	}
	switch {
	case !st.open && (play || step):
		st.open, st.scroll, st.col = true, 0, 0
		m.treeFocus = false
		if b.Kind == doc.BlockImage {
			st.image = imageState{stage: imageLoading, at: st.passed}
			setExt(&m, blockExt, st)
			return m, m.loadImage(b, st.passed), true
		}
	case st.open && (play || step):
		st.open = false
		st.passed++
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
		key:   func(m Model, msg tea.KeyPressMsg) (Model, tea.Cmd, bool) { return m.blockKey(msg) },
		modal: func(m Model) bool { return ext[blockState](m, blockExt).open },
		body: func(m Model, rows, width int) ([]string, bool) {
			b, ok := m.blockStop()
			if !ok || m.otherViewOpen() {
				return nil, false
			}
			return m.blockRows(b, rows, width), true
		},
		sync: Model.syncBlocks,
	})
}
