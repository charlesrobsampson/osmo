package tui

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/doc"
	"github.com/charlesrobsampson/osmo/internal/keys"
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

// otherViewOpen says another feature has the keyboard or the reader's area.
func (m Model) otherViewOpen() bool {
	return slices.ContainsFunc(features, func(f feature) bool {
		return f.name != blockExt && f.modal != nil && f.modal(m)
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

// blockRows is the reader's area while stopped on a block: the marker on the
// word row, or when the block is open its label and as much source as fits.
func (m Model) blockRows(b doc.Block, rows, width int) []string {
	out := make([]string, max(rows, 0))
	label := m.blockLabel(b)
	if rows <= 0 {
		return out
	}
	st := ext[blockState](m, blockExt)
	if !st.open {
		out[wordRow(rows)] = centered(label, width)
		if at := wordRow(rows) + 2; at < rows {
			out[at] = centered("space or enter opens it", width)
		}
		return out
	}
	out[0] = cond.Truncate(label+sep+"space resumes"+sep+"esc closes", width, ellipsis)
	if b.Kind == doc.BlockImage {
		return m.imageRows(out, width)
	}
	top := blockTop(b)
	if top == 2 {
		out[1] = cond.Truncate(diagramNote(b.Lang), width, ellipsis)
	}
	for i, line := range blockLines(b)[min(st.scroll, m.blockScrollMax(b, rows)):] {
		if i+top >= rows {
			break
		}
		out[i+top] = cond.Truncate(line, width, ellipsis)
	}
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

func diagramNote(lang string) string {
	return "not drawn, it needs " + diagramTools[lang] + "; this is the source"
}

func centered(s string, width int) string {
	s = cond.Truncate(s, width, ellipsis)
	return strings.Repeat(" ", (width-cellWidth(s))/2) + s
}

// blockScrollMax is the last first line that still fills the area.
func (m Model) blockScrollMax(b doc.Block, rows int) int {
	return max(len(blockLines(b))-(rows-blockTop(b)), 0)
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
	resume := name == "space" || name == "enter"
	switch {
	case !st.open && resume:
		st.open, st.scroll = true, 0
		if b.Kind == doc.BlockImage {
			st.image = imageState{stage: imageLoading, at: st.passed}
			setExt(&m, blockExt, st)
			return m, m.loadImage(b, st.passed), true
		}
	case st.open && resume:
		st.open = false
		st.passed++
		setExt(&m, blockExt, st)
		m.endHold()
		next, cmd := m.togglePlay()
		return next, cmd, true
	case st.open && name == "esc":
		st.open = false
	case st.open && m.keymap[name] == keys.HoldForward:
		st.scroll = min(st.scroll+1, m.blockScrollMax(b, m.paneRows()))
	case st.open && m.keymap[name] == keys.HoldBack:
		st.scroll = max(st.scroll-1, 0)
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
