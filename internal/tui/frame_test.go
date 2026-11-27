package tui

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

var frameSizes = [][2]int{{120, 30}, {80, 24}, {60, 12}, {40, 9}, {20, 8}, {12, 4}}

// frameModel is a preset at a size, with the stats and keys the preset or the
// width allows, in the color (box) or the plain (ASCII) form.
func frameModel(t *testing.T, preset string, w, h int, color bool) Model {
	t.Helper()
	m := toPreset(t, newPresetModel(t, w, h), preset)
	m.opts.Color = color
	return m
}

// asBars maps every divider glyph of every form to |, so renders of the
// forms can be compared cell for cell.
var asBars = barReplacer()

func barReplacer() *strings.Replacer {
	pairs := []string{"│", "|", "╷", "|", "╵", "|", "┃", "|", "╻", "|", "╹", "|", "+", "|", "#", "|", "─", "-", "━", "-", "=", "-"}
	for _, r := range upGlyphs + downGlyphs {
		pairs = append(pairs, string(r), "|")
	}
	return strings.NewReplacer(pairs...)
}

func TestFrameNeverChangesTheLayout(t *testing.T) {
	for _, p := range layout.Presets() {
		for _, size := range frameSizes {
			t.Run(fmt.Sprintf("%s/%dx%d", p.Name, size[0], size[1]), func(t *testing.T) {
				for _, focus := range []bool{false, true} {
					plain := frameModel(t, p.Name, size[0], size[1], false)
					boxed := frameModel(t, p.Name, size[0], size[1], true)
					if focus {
						plain, boxed = tkey(t, plain, "t"), tkey(t, boxed, "t")
					}
					want := strings.Split(plain.Render(), "\n")
					got := strings.Split(stripSGR(boxed.Render()), "\n")
					if len(got) != size[1] || len(want) != size[1] {
						t.Fatalf("lines: plain %d, box %d, want %d", len(want), len(got), size[1])
					}
					for i := range want {
						if w := lipgloss.Width(got[i]); w > size[0] {
							t.Errorf("focus=%v row %d is %d cells wide on %d", focus, i, w, size[0])
						}
						if asBars.Replace(got[i]) != asBars.Replace(want[i]) {
							t.Errorf("focus=%v row %d differs apart from the bars:\nbox   %q\nplain %q", focus, i, got[i], want[i])
						}
					}
				}
			})
		}
	}
}

func TestFrameJoinsWithoutGaps(t *testing.T) {
	for _, p := range layout.Presets() {
		for _, size := range frameSizes {
			for _, focus := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%dx%d/focus=%v", p.Name, size[0], size[1], focus), func(t *testing.T) {
					m := frameModel(t, p.Name, size[0], size[1], true)
					if focus {
						m = tkey(t, m, "t")
					}
					lines := strings.Split(stripSGR(m.Render()), "\n")
					top := m.height - m.statusRows() - m.paneRows()
					keys := false
					for _, pl := range m.place(m.paused()) {
						keys = keys || pl.Slot == layout.SlotKeys && pl.Rect.W > 0 && pl.Rect.H > 0
					}
					placed := m.place(m.paused())
					for _, pl := range placed {
						r := pl.Rect
						col := -1
						switch {
						case pl.Slot == layout.SlotTree && r.W > 0 && r.H > 0 && m.treeVisible():
							col = r.X + r.W - 1
						case pl.Slot == layout.SlotStats && r.W > 0 && r.H > 0:
							col = r.X
						}
						if col < 0 {
							continue
						}
						ruleAbove, ruleBelow := false, false
						for _, rule := range placed {
							if rule.Slot == layout.SlotRule && rule.Rect.H > 0 {
								ruleAbove = ruleAbove || rule.Rect.Y+rule.Rect.H == r.Y
								ruleBelow = ruleBelow || rule.Rect.Y == r.Y+r.H
							}
						}
						for y := 0; y < r.H; y++ {
							cell := []rune(lines[top+r.Y+y])[col]
							ok := strings.ContainsRune("│┃", cell)
							switch {
							case r.H == 1 && !ruleAbove && !ruleBelow:
								ok = strings.ContainsRune("│┃", cell)
							case y == 0 && !ruleAbove && r.H > 1:
								ok = strings.ContainsRune("╷╻", cell)
							case y == r.H-1 && !ruleBelow && r.H > 1:
								ok = strings.ContainsRune("╵╹", cell)
							}
							if !ok {
								t.Errorf("%s divider row %d/%d is %q, want a joined line\n%s", pl.Slot, y, r.H, cell, strings.Join(lines, "\n"))
								break
							}
						}
						// Against a rule the junction is in the rule's row.
						for _, rule := range placed {
							if rule.Slot != layout.SlotRule || rule.Rect.H == 0 {
								continue
							}
							y := -1
							switch {
							case rule.Rect.Y+rule.Rect.H == r.Y:
								y = rule.Rect.Y
							case rule.Rect.Y == r.Y+r.H:
								y = rule.Rect.Y
							}
							if y >= 0 && !strings.ContainsRune(upGlyphs+downGlyphs, []rune(lines[top+y])[col]) {
								t.Errorf("%s bar meets the rule at row %d with %q", pl.Slot, y, []rune(lines[top+y])[col])
							}
						}
					}
				})
			}
		}
	}
}

func TestFrameMarksTheFocusedPane(t *testing.T) {
	tests := []struct {
		name        string
		color, tree bool
		keys, want  string // want: the tree's divider from the top row down, then where it meets the rule, then the stats divider's
	}{
		{"box, reader has the keys", true, false, "", "╻││┶╻││┵"},
		{"box, tree has the keys", true, true, "", "╻┃┃┹╷││┴"},
		{"box, search open", true, false, "/", "╻┃┃┹╷││┴"},
		{"box, marks open", true, false, "M", "╻┃┃┹╷││┴"},
		{"plain, reader has the keys", false, false, "", "|||+|||+"},
		{"plain, tree has the keys", false, true, "", "#||#|||+"},
		{"plain, search open", false, false, "/", "#||#|||+"},
		{"plain, marks open", false, false, "M", "#||#|||+"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := frameModel(t, "cockpit", 100, 30, tt.color)
			if tt.tree {
				m = tkey(t, m, "t")
			}
			for _, k := range tt.keys {
				m = tkey(t, m, string(k))
			}
			lines := strings.Split(stripSGR(m.Render()), "\n")
			top := m.height - m.statusRows() - m.paneRows()
			var treeBar, statsBar []rune
			for _, pl := range m.place(m.paused()) {
				r := pl.Rect
				for _, y := range []int{0, 1, r.H - 1, r.H} {
					row := []rune(lines[top+r.Y+y])
					switch pl.Slot {
					case layout.SlotTree:
						treeBar = append(treeBar, row[r.X+r.W-1])
					case layout.SlotStats:
						statsBar = append(statsBar, row[r.X])
					}
				}
			}
			got := string(treeBar) + string(statsBar)
			if got != tt.want {
				t.Errorf("tree then stats divider (top, second and bottom row, then the rule under both) = %q, want %q\n%s", got, tt.want, strings.Join(lines, "\n"))
			}
		})
	}
}

// TestFrameGoldens pins every preset in the box form (colors removed) and the
// plain form, with the reader and with the tree holding the keys.
func TestFrameGoldens(t *testing.T) {
	var b strings.Builder
	for _, size := range [][2]int{{100, 30}, {60, 12}, {20, 8}} {
		for _, p := range layout.Presets() {
			for _, form := range []string{"box", "plain"} {
				for _, tree := range []bool{false, true} {
					m := frameModel(t, p.Name, size[0], size[1], form == "box")
					if tree {
						m = tkey(t, m, "t")
					}
					fmt.Fprintf(&b, "== %s %dx%d %s tree-keys=%v\n", p.Name, size[0], size[1], form, tree)
					for _, l := range strings.Split(stripSGR(m.Render()), "\n") {
						fmt.Fprintf(&b, "|%s|\n", l)
					}
				}
			}
		}
	}
	golden(t, "testdata/frames.golden", b.String())
}

func TestFrameUsesTheFrameColor(t *testing.T) {
	m := frameModel(t, "cockpit", 100, 30, true)
	m.opts.Theme = DefaultTheme()
	m.opts.Theme.Frame = 99
	if out := m.Render(); !strings.Contains(out, "38;5;99m╻") {
		t.Errorf("end cap is not in the frame color:\n%q", out)
	}
	m.opts.Color = false
	if out := m.Render(); strings.Contains(out, "\x1b[38;5;99m") {
		t.Error("the plain form has color")
	}
}

func TestFrameDimsOnlyTheLightBody(t *testing.T) {
	const faint, bright = "\x1b[2;38;5;244m", "\x1b[38;5;244m"
	tests := []struct {
		name string
		tree bool
		want []string
		not  []string
	}{
		{"reader has the keys", false, []string{faint + "│", bright + "╻", bright + "┶"}, []string{faint + "╻", faint + "┶"}},
		{"tree has the keys", true, []string{faint + "│", bright + "┃", bright + "╻"}, []string{faint + "┃"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := frameModel(t, "cockpit", 100, 30, true)
			if tt.tree {
				m = tkey(t, m, "t")
			}
			out := m.Render()
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("render lacks %q", w)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(out, n) {
					t.Errorf("render has %q", n)
				}
			}
		})
	}
}
