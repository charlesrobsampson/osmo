package tui

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

var allPanes = []layout.Slot{layout.SlotReader, layout.SlotTree, layout.SlotStats, layout.SlotKeys}

// focusing puts the keys in the pane s without walking there with ctrl+w h j k l.
func focusing(m Model, s layout.Slot) Model {
	m.paneFocus, m.treeFocus = s, false
	if s == layout.SlotReader {
		m.paneFocus = 0
	}
	return m
}

func assertScreenIntact(t *testing.T, m Model) {
	t.Helper()
	if r := rectOf(m, layout.SlotReader); r.W <= 0 || r.H <= 0 {
		t.Fatalf("%dx%d: reader has %v", m.width, m.height, r)
	}
	lines := strings.Split(m.Render(), "\n")
	if len(lines) != m.height {
		t.Fatalf("%dx%d: %d rows drawn", m.width, m.height, len(lines))
	}
	for i, line := range lines {
		if w := cellWidth(line); w > m.width {
			t.Fatalf("%dx%d: row %d is %d wide", m.width, m.height, i, w)
		}
	}
}

// Each pane, from each preset, moved to each edge by the chord and by the
// command, ends in the same rows; up and down give it a row of its own that
// spans the screen.
func TestEveryPaneMovesEveryWayFromEveryPreset(t *testing.T) {
	chords := map[string]string{"left": "H", "right": "L", "up": "K", "down": "J"}
	for _, preset := range layout.Presets() {
		for _, pane := range allPanes {
			for edge, chordKey := range chords {
				t.Run(fmt.Sprintf("%s %s %s", preset.Name, pane, edge), func(t *testing.T) {
					start := toPreset(t, newPresetModel(t, 160, 40), preset.Name)
					byChord := chord(t, focusing(start, pane), chordKey)
					byCommand, _ := command(t, start, fmt.Sprintf("move %s %s", pane, edge))
					if !reflect.DeepEqual(byChord.Arrangement().Rows, byCommand.Arrangement().Rows) {
						t.Fatalf("chord gives %v, command gives %v", byChord.Arrangement().Rows, byCommand.Arrangement().Rows)
					}
					assertScreenIntact(t, byChord)
					if _, err := start.Arrangement().MoveShown(pane, layout.Dir(map[string]layout.Dir{"left": layout.Left, "right": layout.Right, "up": layout.Up, "down": layout.Down}[edge]), start.paneShown(start.treeWanted())); err != nil {
						if !reflect.DeepEqual(byChord.Arrangement().Rows, layout.Natural().Rows) {
							t.Errorf("a refused move (%v) changed the rows to %v", err, byChord.Arrangement().Rows)
						}
						return
					}
					if preset.Tabbed && pane == layout.SlotKeys {
						if !reflect.DeepEqual(byChord.Arrangement().Rows, layout.Natural().Rows) || !strings.Contains(message(byCommand), "tab of the stats pane") {
							t.Errorf("keys moved in a tabbed preset: %v, %q", byChord.Arrangement().Rows, message(byCommand))
						}
						return
					}
					rows := byChord.Arrangement().Rows
					at := map[string]int{"up": 0, "down": len(rows) - 1}[edge]
					if edge == "up" || edge == "down" {
						if !reflect.DeepEqual(rows[at], []layout.Slot{pane}) {
							t.Fatalf("rows %v: %s is not alone at the %s", rows, pane, edge)
						}
						if r := rectOf(byChord, pane); r.W > 0 && r.W != 160 {
							t.Errorf("%s alone in a row is %d wide, want the full 160", pane, r.W)
						}
					}
				})
			}
		}
	}
}

func TestPaneAloneTakesTheWidthAndShareOfTheHeight(t *testing.T) {
	m, _ := command(t, cockpit(t), "move tree up")
	tree, reader, keys, rule := rectOf(m, layout.SlotTree), rectOf(m, layout.SlotReader), rectOf(m, layout.SlotKeys), rectOf(m, layout.SlotRule)
	if tree.W != m.width || tree.Y != 0 || rule.Y != tree.H || reader.Y != rule.Y+rule.H {
		t.Errorf("tree %v, reader %v: want the tree across the top, the reader under it", tree, reader)
	}
	if tree.H+reader.H+keys.H+2*rule.H != m.paneRows() || abs(tree.H-reader.H) > 1 {
		t.Errorf("heights %d, %d and %d of %d rows: the tree and reader should share what the keys leave", tree.H, reader.H, keys.H, m.paneRows())
	}
	if !strings.Contains(m.Render(), "Tree") {
		t.Errorf("the tree is not drawn:\n%s", m.Render())
	}
}

func abs(n int) int { return max(n, -n) }

func TestResizeAloneAndSharedPanesChangeHeightAndWidthByName(t *testing.T) {
	m, _ := command(t, cockpit(t), "move tree up")
	was := rectOf(m, layout.SlotTree)
	m, _ = command(t, m, "resize tree +3")
	if got := rectOf(m, layout.SlotTree); got.H != was.H+3 || got.W != was.W {
		t.Errorf("tree %v after +3, was %v: want 3 rows taller and as wide", got, was)
	}
	m = chord(t, focusing(m, layout.SlotTree), "-")
	if got := rectOf(m, layout.SlotTree); got.H != was.H+2 {
		t.Errorf("tree %d tall after ctrl-w -, want %d", got.H, was.H+2)
	}
	stats := rectOf(m, layout.SlotStats)
	m, _ = command(t, m, "resize stats width +4")
	if got := rectOf(m, layout.SlotStats); got.W != stats.W+4 || got.H != stats.H {
		t.Errorf("stats %v after width +4, was %v: want 4 wider and as tall", got, stats)
	}
	keys := rectOf(m, layout.SlotKeys).H
	m, _ = command(t, m, "resize keys +1")
	if got := rectOf(m, layout.SlotKeys); got.H != keys+1 {
		t.Errorf("keys %d tall, want %d", got.H, keys+1)
	}
}

func TestMoveCommandWords(t *testing.T) {
	tests := []struct {
		line string
		rows [][]layout.Slot
		say  string
	}{
		{"move tree row top", [][]layout.Slot{{layout.SlotTree}, {layout.SlotReader, layout.SlotStats}, {layout.SlotKeys}}, "moved tree up"},
		{"move stats row bottom", [][]layout.Slot{{layout.SlotTree, layout.SlotReader}, {layout.SlotKeys}, {layout.SlotStats}}, "moved stats down"},
		{"move tree top", [][]layout.Slot{{layout.SlotTree}, {layout.SlotReader, layout.SlotStats}, {layout.SlotKeys}}, "moved tree up"},
		{"move reader row left", nil, "use top or bottom"},
		{"move reader row", nil, `no edge "row"`},
		{"move reader row top extra", nil, "Try :move tree right or :move tree row top"},
	}
	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			m, _ := command(t, cockpit(t), tt.line)
			if !strings.Contains(message(m), tt.say) {
				t.Errorf("status = %q, want %q", message(m), tt.say)
			}
			want := tt.rows
			if want == nil {
				want = layout.Natural().Rows
			}
			if got := m.Arrangement().Rows; !reflect.DeepEqual(got, want) {
				t.Errorf("rows = %v, want %v", got, want)
			}
		})
	}
}

// The reader stays on the screen, and the rows are as wide and tall as the
// terminal, whatever has been done to the panes.
func TestReaderStaysOnEveryScreenSize(t *testing.T) {
	steps := []string{"move tree up", "move stats up", "move keys left", "move reader down", "resize tree +100",
		"resize stats +100", "resize keys +100", "move tree right", "move reader left", "move keys top", "resize tree -100"}
	for _, preset := range layout.Presets() {
		for _, size := range [][2]int{{20, 8}, {40, 10}, {60, 12}, {100, 20}, {200, 60}} {
			m := toPreset(t, newPresetModel(t, size[0], size[1]), preset.Name)
			for _, line := range steps {
				m, _ = command(t, m, line)
				assertScreenIntact(t, m)
			}
		}
	}
}

func TestArrangementThatDoesNotFitFallsBackToThePreset(t *testing.T) {
	m, _ := command(t, cockpit(t), "move keys left")
	natural := cockpit(t)
	for _, s := range allPanes {
		if got, want := rectOf(m, s), rectOf(natural, s); got != want {
			t.Errorf("on 100 columns %s is at %v, want the preset's %v", s, got, want)
		}
	}
	m = resize(t, m, 200, 40)
	if k, r := rectOf(m, layout.SlotKeys), rectOf(m, layout.SlotReader); k.X != 0 || k.Y != r.Y || k.W == 200 {
		t.Errorf("on 200 columns keys %v and reader %v: want the keys at the left of the reader's row", k, r)
	}
	m = resize(t, m, 100, 20)
	if got, want := rectOf(m, layout.SlotKeys), rectOf(natural, layout.SlotKeys); got != want {
		t.Errorf("back on 100 columns keys are at %v, want %v", got, want)
	}
}

func TestTabPutsTheRowsBack(t *testing.T) {
	m, _ := command(t, cockpit(t), "move tree up")
	m, _ = command(t, m, "resize tree +2")
	for range layout.Presets() {
		m, _ = send(t, m, tabKey)
	}
	if m.preset().Name != "cockpit" || !reflect.DeepEqual(m.Arrangement().Rows, layout.Natural().Rows) || len(m.Arrangement().Tall) != 0 {
		t.Errorf("after a round of tab: %+v", m.Arrangement())
	}
}

func TestPaneFocusFollowsRows(t *testing.T) {
	m, _ := command(t, cockpit(t), "move tree up")
	m = chord(t, focusing(m, layout.SlotReader), "k")
	if got := m.focused(); got != layout.SlotTree {
		t.Errorf("focus is %s after ctrl-w k from the reader, want the tree above it", got)
	}
}

// On a screen too narrow for the tree and stats they are not drawn, so the
// reader is alone in its row even though the arrangement lists them with it.
func TestPaneAmongHiddenPanesIsAlone(t *testing.T) {
	m := toPreset(t, newPresetModel(t, 50, 20), "cockpit")
	m = chord(t, focusing(m, layout.SlotReader), "L")
	want := [][]layout.Slot{{layout.SlotTree, layout.SlotStats}, {layout.SlotKeys, layout.SlotReader}}
	if got := m.Arrangement().Rows; !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want the reader to join the keys row: %v", got, want)
	}
	assertScreenIntact(t, m)
}
