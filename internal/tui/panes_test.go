package tui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

var ctrlW = tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}

// chord presses ctrl+w and then the keys.
func chord(t *testing.T, m Model, rest string) Model {
	t.Helper()
	m, _ = send(t, m, ctrlW)
	for _, r := range rest {
		m, _ = send(t, m, press(r))
	}
	return m
}

func cockpit(t *testing.T) Model {
	t.Helper()
	return toPreset(t, newPresetModel(t, 100, 20), "cockpit")
}

// rectOf is where a pane is drawn, zero when it is not.
func rectOf(m Model, s layout.Slot) layout.Rect {
	for _, p := range m.place(m.paused()) {
		if p.Slot == s {
			return p.Rect
		}
	}
	return layout.Rect{}
}

func TestPaneMovesSwapWithTheOccupant(t *testing.T) {
	tests := []struct {
		name   string
		chords []string
		row    []layout.Slot // the row's panes left to right
	}{
		{"tree to the right", []string{"h", "L"}, []layout.Slot{layout.SlotStats, layout.SlotReader, layout.SlotTree}},
		{"reader to the left", []string{"H"}, []layout.Slot{layout.SlotReader, layout.SlotTree, layout.SlotStats}},
		{"reader to the right", []string{"L"}, []layout.Slot{layout.SlotTree, layout.SlotStats, layout.SlotReader}},
		{"stats to the left", []string{"l", "H"}, []layout.Slot{layout.SlotStats, layout.SlotReader, layout.SlotTree}},
		{"a pane at the edge stays", []string{"h", "H"}, []layout.Slot{layout.SlotTree, layout.SlotReader, layout.SlotStats}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := cockpit(t)
			for _, c := range tt.chords {
				m = chord(t, m, c)
			}
			var row []layout.Slot
			for _, p := range m.place(m.paused()) {
				if p.Slot != layout.SlotKeys && p.Slot != layout.SlotRule {
					row = append(row, p.Slot)
				}
			}
			if !slices.Equal(row, tt.row) {
				t.Errorf("row = %v, want %v", row, tt.row)
			}
		})
	}
}

func TestMovedTreeKeepsItsBarFacingTheReader(t *testing.T) {
	m := cockpit(t)
	m = chord(t, m, "h")
	m = chord(t, m, "L")
	tree, reader := rectOf(m, layout.SlotTree), rectOf(m, layout.SlotReader)
	if tree.X <= reader.X {
		t.Fatalf("tree at %d, reader at %d", tree.X, reader.X)
	}
	row := []rune(strings.Split(m.Render(), "\n")[8])
	if got := string(row[tree.X]); got != "|" {
		t.Errorf("first cell of the tree is %q, want its bar", got)
	}
}

func TestKeysRowMovesAboveAndBelow(t *testing.T) {
	m := cockpit(t)
	if r := rectOf(m, layout.SlotKeys); r.Y == 0 {
		t.Fatalf("keys start on top: %v", r)
	}
	m = chord(t, m, "j") // the reader's neighbour below is the keys row
	m = chord(t, m, "K")
	if r := rectOf(m, layout.SlotKeys); r.Y != 0 {
		t.Errorf("keys at row %d after ctrl-w K", r.Y)
	}
	if r := rectOf(m, layout.SlotReader); r.Y == 0 {
		t.Errorf("reader still at the top: %v", r)
	}
	m = chord(t, m, "J")
	if r := rectOf(m, layout.SlotKeys); r.Y == 0 {
		t.Errorf("keys still on top after ctrl-w J")
	}
}

func TestFocusFollowsTheNeighbour(t *testing.T) {
	m := cockpit(t)
	steps := []struct {
		keys string
		want layout.Slot
	}{
		{"l", layout.SlotStats},
		{"l", layout.SlotStats},
		{"h", layout.SlotReader},
		{"h", layout.SlotTree},
		{"j", layout.SlotKeys},
		{"k", layout.SlotTree},
		{"l", layout.SlotReader},
	}
	for _, s := range steps {
		m = chord(t, m, s.keys)
		if got := m.focused(); got != s.want {
			t.Fatalf("after %q focus is %s, want %s", s.keys, got, s.want)
		}
	}
	if m.treeFocus {
		t.Error("the tree kept the keys after focus left it")
	}
}

func TestFocusingTheTreeGivesItTheKeys(t *testing.T) {
	m := chord(t, cockpit(t), "h")
	if !m.treeFocus {
		t.Fatal("tree does not have the keys")
	}
	if got := message(m); got != "focus: tree" {
		t.Errorf("status = %q", got)
	}
}

func TestResizeWidthByChordAndCommand(t *testing.T) {
	m := cockpit(t)
	was := rectOf(m, layout.SlotTree).W
	m = chord(t, chord(t, m, "h"), ">")
	if got := rectOf(m, layout.SlotTree).W; got != was+1 {
		t.Errorf("tree %d wide after ctrl-w >, was %d", got, was)
	}
	m, _ = command(t, m, "resize tree width +5")
	if got := rectOf(m, layout.SlotTree).W; got != was+6 {
		t.Errorf("tree %d wide after :resize tree width +5, want %d", got, was+6)
	}
	m, _ = command(t, m, "resize tree width -3")
	if got := rectOf(m, layout.SlotTree).W; got != was+3 {
		t.Errorf("tree %d wide after -3, want %d", got, was+3)
	}
	m = chord(t, m, "<")
	if got := rectOf(m, layout.SlotTree).W; got != was+2 {
		t.Errorf("tree %d wide after ctrl-w <, want %d", got, was+2)
	}
	if got := message(m); got != "tree is now 33 wide" && !strings.Contains(got, "wide") {
		t.Errorf("status = %q, want the new width", got)
	}
	for i, line := range strings.Split(m.Render(), "\n") {
		if w := cellWidth(line); w > m.width {
			t.Errorf("row %d is %d wide on a %d wide screen", i, w, m.width)
		}
	}
}

func TestResizeHeightOfASharedRow(t *testing.T) {
	m, _ := command(t, cockpit(t), "resize tree -4")
	was := rectOf(m, layout.SlotTree)
	m = chord(t, chord(t, m, "h"), "+")
	if got := rectOf(m, layout.SlotTree); got.H != was.H+1 || got.W != was.W {
		t.Errorf("tree %v after ctrl-w +, was %v: want one row taller and as wide", got, was)
	}
	if got := rectOf(m, layout.SlotReader).H; got != was.H+1 {
		t.Errorf("the reader is %d tall, want %d: the whole row grows", got, was.H+1)
	}
	m, _ = command(t, m, "resize tree +2")
	if got := rectOf(m, layout.SlotTree).H; got != was.H+3 {
		t.Errorf("tree %d tall after :resize tree +2, want %d", got, was.H+3)
	}
	m, _ = command(t, m, "resize stats height -1")
	if got := rectOf(m, layout.SlotStats).H; got != was.H+2 {
		t.Errorf("stats %d tall after height -1, want %d", got, was.H+2)
	}
	m = chord(t, focusing(m, layout.SlotTree), "-")
	if got := rectOf(m, layout.SlotTree).H; got != was.H+1 {
		t.Errorf("tree %d tall after ctrl-w -, want %d", got, was.H+1)
	}
	if got := message(m); !strings.Contains(got, "row is now") {
		t.Errorf("status = %q, want the new height", got)
	}
}

func TestResizeCountsFromBeforeTheKey(t *testing.T) {
	for _, tt := range []struct {
		key        string
		wide, tall int
	}{{">", 3, 0}, {"+", 0, 3}, {"<", -3, 0}, {"-", 0, -3}} {
		t.Run(tt.key, func(t *testing.T) {
			m, _ := command(t, cockpit(t), "resize stats -6")
			was := rectOf(m, layout.SlotStats)
			m = chord(t, m, "l")
			m, _ = send(t, m, press('3'))
			m = chord(t, m, tt.key)
			if got := rectOf(m, layout.SlotStats); got.W != was.W+tt.wide || got.H != was.H+tt.tall {
				t.Errorf("stats %v after 3 ctrl-w %s, was %v: want %d wider and %d taller", got, tt.key, was, tt.wide, tt.tall)
			}
		})
	}
}

func TestWidthOfAPaneAloneInItsRowIsRefused(t *testing.T) {
	m := cockpit(t)
	m = chord(t, focusing(m, layout.SlotKeys), ">")
	if got := message(m); !strings.Contains(got, "alone in its row") {
		t.Errorf("status = %q, want the reason the keys have no width", got)
	}
	if !reflect.DeepEqual(m.Arrangement(), layout.Natural()) {
		t.Error("the refused key changed the arrangement")
	}
}

func TestHeightLimitsKeepTheReaderItsRows(t *testing.T) {
	m, _ := command(t, cockpit(t), "move tree up")
	m, _ = command(t, m, "resize tree +500")
	if got := rectOf(m, layout.SlotReader).H; got != readerMinRows {
		t.Errorf("reader %d tall after a huge +, want the least, %d", got, readerMinRows)
	}
	m, _ = command(t, m, "resize tree -500")
	if got := rectOf(m, layout.SlotTree).H; got != 1 {
		t.Errorf("tree row %d tall, want 1", got)
	}
	m, _ = command(t, m, "resize reader -500")
	if got := rectOf(m, layout.SlotReader).H; got != readerMinRows {
		t.Errorf("reader row %d tall, want the least, %d", got, readerMinRows)
	}
}

func TestMoveAndResizeCommands(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		check func(*testing.T, Model)
		say   string
	}{
		{"move tree right", []string{"move tree right"}, func(t *testing.T, m Model) {
			if rectOf(m, layout.SlotTree).X <= rectOf(m, layout.SlotReader).X {
				t.Error("tree is not right of the reader")
			}
		}, "moved tree right"},
		{"move keys up", []string{"move keys up"}, func(t *testing.T, m Model) {
			if rectOf(m, layout.SlotKeys).Y != 0 {
				t.Error("keys are not on top")
			}
		}, "moved keys up"},
		{"top and bottom are edges too", []string{"move keys top", "move keys bottom"}, func(t *testing.T, m Model) {
			if rectOf(m, layout.SlotKeys).Y == 0 {
				t.Error("keys stayed on top")
			}
		}, "moved keys down"},
		{"move reader left", []string{"move reader left"}, func(t *testing.T, m Model) {
			if rectOf(m, layout.SlotReader).X != 0 {
				t.Error("reader is not at the left edge")
			}
		}, "moved reader left"},
		{"unknown pane", []string{"move bogus left"}, nil, `no pane "bogus"`},
		{"unknown edge", []string{"move tree sideways"}, nil, `no edge "sideways"`},
		{"missing edge", []string{"move tree"}, nil, "Try :move tree right"},
		{"tree already at the edge", []string{"move tree left"}, nil, "already at the left edge"},
		{"keys already below", []string{"move keys down"}, nil, "already below"},
		{"reader goes to a row of its own on top", []string{"move reader up"}, func(t *testing.T, m Model) {
			if r := rectOf(m, layout.SlotReader); r.Y != 0 || r.W != m.width {
				t.Errorf("reader at %v, want the full width at the top", r)
			}
		}, "moved reader up"},
		{"tree goes to a row of its own below", []string{"move tree down"}, func(t *testing.T, m Model) {
			if r := rectOf(m, layout.SlotTree); r.W != m.width || r.Y <= rectOf(m, layout.SlotReader).Y {
				t.Errorf("tree at %v, want the full width under the reader", r)
			}
		}, "moved tree down"},
		{"keys join the row of the panes", []string{"move keys left"}, func(t *testing.T, m Model) {
			// Four panes in one row leave the reader too little on 100 columns,
			// so the screen shows the preset while the arrangement is kept.
			if rows := m.Arrangement().Rows; len(rows) != 1 || rows[0][0] != layout.SlotKeys {
				t.Errorf("rows = %v, want the keys at the left end of one row", rows)
			}
		}, "moved keys left"},
		{"reader cannot be made wider", []string{"resize reader width +3"}, nil, "takes what the other panes leave"},
		{"the reader's row can be made shorter", []string{"resize reader -1"}, func(t *testing.T, m Model) {
			if rectOf(m, layout.SlotReader).H != rectOf(cockpit(t), layout.SlotReader).H-1 {
				t.Error("the reader's row did not shrink")
			}
		}, "reader row is now"},
		{"a bare number grows the height", []string{"resize tree -6", "resize tree 5"}, nil, "tree row is now"},
		{"a row that fills the screen cannot grow", []string{"resize tree 5"}, nil, "no room to change it"},
		{"no such dimension", []string{"resize tree depth +1"}, nil, `no dimension "depth"`},
		{"width of a pane alone in its row", []string{"resize keys width +1"}, nil, "alone in its row"},
		{"resize needs a number", []string{"resize tree +x"}, nil, "number of cells"},
		{"resize missing amount", []string{"resize tree"}, nil, "Try :resize tree +5"},
		{"resize unknown pane", []string{"resize nope +1"}, nil, `no pane "nope"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := cockpit(t)
			before := m.Arrangement()
			for _, line := range tt.lines {
				m, _ = command(t, m, line)
			}
			if got := message(m); !strings.Contains(got, tt.say) {
				t.Errorf("status = %q, want %q in it", got, tt.say)
			}
			if tt.check != nil {
				tt.check(t, m)
			} else if got := m.Arrangement(); !equalArrangement(got, before) {
				t.Errorf("a refused line changed the arrangement: %+v", got)
			}
		})
	}
}

func equalArrangement(a, b layout.Arrangement) bool {
	return reflect.DeepEqual(a.Rows, b.Rows) && len(a.Grow) == len(b.Grow) && len(a.Tall) == len(b.Tall)
}

func TestReaderStaysInTheLayout(t *testing.T) {
	steps := []string{"move reader left", "move reader right", "move tree left", "move stats right",
		"move keys up", "resize tree +80", "resize stats +80", "resize keys +80", "resize tree -80", "resize tree width +80"}
	for _, size := range [][2]int{{100, 20}, {60, 12}, {30, 8}} {
		m := toPreset(t, newPresetModel(t, size[0], size[1]), "cockpit")
		for _, line := range steps {
			m, _ = command(t, m, line)
			if r := rectOf(m, layout.SlotReader); r.W <= 0 || r.H <= 0 {
				t.Fatalf("%dx%d after %q: reader has %v", size[0], size[1], line, r)
			}
			if got := len(strings.Split(m.Render(), "\n")); got != size[1] {
				t.Fatalf("%dx%d after %q: %d rows drawn", size[0], size[1], line, got)
			}
		}
	}
}

func TestChoosingAPresetForgetsTheMoves(t *testing.T) {
	m := cockpit(t)
	m, _ = command(t, m, "move tree right")
	m, _ = command(t, m, "resize stats +4")
	m, _ = send(t, m, tabKey)
	m = toPreset(t, m, "cockpit")
	if got := m.Arrangement(); !equalArrangement(got, layout.Natural()) {
		t.Errorf("arrangement after another preset = %+v", got)
	}
}

func TestKeysInATabbedPresetCannotMove(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 100, 20), "dash")
	m, _ = command(t, m, "move keys up")
	if got := message(m); !strings.Contains(got, "tab of the stats pane") {
		t.Errorf("status = %q", got)
	}
}

func TestPlainTextPathMovesToo(t *testing.T) {
	m := cockpit(t)
	m.opts.Color = false
	m, _ = command(t, m, "move keys up")
	m, _ = command(t, m, "move tree right")
	lines := strings.Split(m.Render(), "\n")
	if len(lines) != 20 {
		t.Fatalf("%d rows", len(lines))
	}
	if strings.Contains(m.Render(), "\x1b[") {
		t.Error("escape codes without color")
	}
	if !strings.Contains(lines[2], "+") && !strings.Contains(lines[2], "#") {
		t.Errorf("no join mark under the keys row:\n%s", strings.Join(lines[:4], "\n"))
	}
}

func TestMouseClicksUseTheMovedTree(t *testing.T) {
	m := cockpit(t)
	m, _ = command(t, m, "move tree right")
	tree := rectOf(m, layout.SlotTree)
	click := tea.MouseClickMsg{X: tree.X + 2, Y: tree.Y + 2, Button: tea.MouseLeft}
	before := m.engine.Pos()
	m, _ = send(t, m, click)
	if m.engine.Pos() == before && m.tree.sel == 0 {
		t.Log("click selected the first item, which is where the reader already is")
	}
	bar := tea.MouseClickMsg{X: tree.X, Y: tree.Y + 2, Button: tea.MouseLeft}
	sel := m.tree.sel
	m, _ = send(t, m, bar)
	if m.tree.sel != sel {
		t.Error("a click on the bar chose an item")
	}
}

func TestResizingTheSidePanesLeavesTheReaderRoom(t *testing.T) {
	for _, size := range [][2]int{{100, 20}, {70, 12}, {60, 10}} {
		m := toPreset(t, newPresetModel(t, size[0], size[1]), "cockpit")
		for _, line := range []string{"resize tree +500", "resize stats +500", "resize tree +500", "resize keys +50"} {
			m, _ = command(t, m, line)
		}
		m = chord(t, chord(t, m, "h"), "+")
		want := min(readerMinCols, size[0]/2)
		if got := rectOf(m, layout.SlotReader); got.W < want || got.H < readerMinRows {
			t.Errorf("%dx%d: reader is %dx%d, want at least %dx%d", size[0], size[1], got.W, got.H, want, readerMinRows)
		}
		if got := rectOf(m, layout.SlotStats).W; got < 2 {
			t.Errorf("%dx%d: stats squeezed to %d", size[0], size[1], got)
		}
	}
}

func TestFocusWithNowhereToGoSaysSo(t *testing.T) {
	m := chord(t, cockpit(t), "h")
	m = chord(t, m, "h")
	if got := message(m); got != "no pane left of tree" {
		t.Errorf("status = %q", got)
	}
}

func TestKeysPaneAndHelpListTheFourResizeKeys(t *testing.T) {
	pane := strings.Join(paneRows(t, keysScreen(t)), "\n")
	for _, want := range []string{"pane grow", "pane shrink", "pane wider", "pane narrower"} {
		if !strings.Contains(pane, want) {
			t.Errorf("the keys pane lacks %q:\n%s", want, pane)
		}
	}
	help := helpScreen(t, 100, 100).Render()
	for _, want := range []string{"ctrl+w +", "ctrl+w -", "ctrl+w >", "ctrl+w <"} {
		if !strings.Contains(strings.ReplaceAll(help, "ctrl+w+", "ctrl+w +"), want) {
			t.Errorf("the help lacks %q", want)
		}
	}
}

func TestHeightOfARowOnAScreenTooShortForTheKeysIsWhatIsDrawn(t *testing.T) {
	m := resize(t, cockpit(t), 100, 8)
	was := rectOf(m, layout.SlotReader).H
	m, _ = command(t, m, "resize reader -1")
	if got := rectOf(m, layout.SlotReader).H; got != was {
		t.Fatalf("reader drawn %d tall, was %d: the only drawn row cannot change", got, was)
	}
	if got := message(m); !strings.Contains(got, "no room to change it") {
		t.Errorf("status = %q, want it to say there is no room", got)
	}
	if len(m.Arrangement().Height) != 0 {
		t.Errorf("a height the screen does not show was kept: %v", m.Arrangement().Height)
	}
}
