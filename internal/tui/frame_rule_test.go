package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

const (
	crossGlyphs = "┼┽┾┿╀╁╂╃╄╅╆╇╈╉╊╋"
	upGlyphs    = "┴┵┶┷┸┹┺┻" + crossGlyphs
	downGlyphs  = "┬┭┮┯┰┱┲┳" + crossGlyphs
)

// stackings are the arrangements the rule tests draw, as the :move lines that
// make them from the cockpit.
var stackings = []struct {
	name  string
	moves []string
}{
	{"keys under the row", nil},
	{"tree row on top", []string{"move tree row top"}},
	{"stats row at the bottom", []string{"move stats row bottom"}},
	{"shared row between", []string{"move reader row top"}},
	{"three rows", []string{"move tree row top", "move stats row bottom"}},
}

func stacked(t *testing.T, w, h int, color bool, moves ...string) Model {
	t.Helper()
	m := frameModel(t, "cockpit", w, h, color)
	for _, line := range moves {
		m, _ = command(t, m, line)
	}
	return m
}

// ruleRows are the screen lines the rules are drawn on.
func ruleRows(m Model) []int {
	top := m.height - m.statusRows() - m.paneRows()
	var ys []int
	for _, p := range m.place(m.paused()) {
		if p.Slot == layout.SlotRule && p.Rect.H > 0 {
			ys = append(ys, top+p.Rect.Y)
		}
	}
	return ys
}

// cellAt is the cell at column x of a line, a space past its end.
func cellAt(line string, x int) rune {
	if cells := []rune(line); x < len(cells) {
		return cells[x]
	}
	return ' '
}

func TestRulesJoinTheVerticalDividers(t *testing.T) {
	for _, s := range stackings {
		t.Run(s.name, func(t *testing.T) {
			m := stacked(t, 100, 30, true, s.moves...)
			lines := strings.Split(stripSGR(m.Render()), "\n")
			rules := ruleRows(m)
			if len(rules) == 0 {
				t.Fatalf("no rule drawn\n%s", strings.Join(lines, "\n"))
			}
			top := m.height - m.statusRows() - m.paneRows()
			for _, y := range rules {
				row := []rune(lines[y])
				for x, cell := range row {
					above, below := cellAt(lines[y-1], x), cellAt(lines[y+1], x)
					wantUp := strings.ContainsRune("│┃", above)
					wantDown := strings.ContainsRune("│┃", below)
					var ok bool
					switch {
					case wantUp && wantDown:
						ok = strings.ContainsRune(crossGlyphs, cell)
					case wantUp:
						ok = strings.ContainsRune(upGlyphs, cell) && !strings.ContainsRune(crossGlyphs, cell)
					case wantDown:
						ok = strings.ContainsRune(downGlyphs, cell) && !strings.ContainsRune(crossGlyphs, cell)
					default:
						ok = strings.ContainsRune("─━", cell)
					}
					if !ok {
						t.Fatalf("rule row %d cell %d is %q (bar above %q, below %q)\n%s", y-top, x, cell, above, below, strings.Join(lines, "\n"))
					}
				}
			}
		})
	}
}

func TestRulesTakeOneRowAndLoseNoPane(t *testing.T) {
	tests := []struct {
		name  string
		keys  string
		rules int
	}{
		{"all shown", "", 1},
		{"keys hidden", "K", 0},
		{"stats hidden", "i", 1},
		{"keys and stats hidden", "Ki", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := stacked(t, 100, 30, true)
			for _, k := range tt.keys {
				m = tkey(t, m, string(k))
			}
			if got := len(ruleRows(m)); got != tt.rules {
				t.Errorf("%d rules, want %d\n%s", got, tt.rules, m.Render())
			}
			rows := 0
			for _, p := range m.place(m.paused()) {
				if p.Rect.X == 0 {
					rows += p.Rect.H
				}
			}
			if rows != m.paneRows() {
				t.Errorf("the panes cover %d of %d rows", rows, m.paneRows())
			}
		})
	}
}

func TestRulesMarkTheFocusedPane(t *testing.T) {
	for _, color := range []bool{true, false} {
		reader := stacked(t, 100, 30, color)
		tree := tkey(t, reader, "t")
		line := func(m Model) string {
			return strings.Split(stripSGR(m.Render()), "\n")[ruleRows(m)[0]]
		}
		if line(reader) == line(tree) {
			t.Errorf("color=%v: the rule is the same with the reader and the tree focused: %q", color, line(reader))
		}
		heavy, light := "━", "─"
		if !color {
			heavy, light = "=", "-"
		}
		r := rectOf(reader, layout.SlotReader)
		cells := []rune(line(reader))
		if got := string(cells[r.X+r.W/2]); got != heavy {
			t.Errorf("color=%v: under the focused reader the rule is %q, want %q", color, got, heavy)
		}
		if got := string(cells[0:1]); got == heavy {
			t.Errorf("color=%v: the rule is heavy under the tree while the reader has the focus", color)
		}
		cells = []rune(line(tree))
		if got := string(cells[r.X+r.W/2]); got != light {
			t.Errorf("color=%v: with the tree focused the rule under the reader is %q, want %q", color, got, light)
		}
	}
}

func TestPlainRulesUseASCIIAndNoColor(t *testing.T) {
	for _, s := range stackings {
		t.Run(s.name, func(t *testing.T) {
			m := stacked(t, 100, 30, false, s.moves...)
			out := m.Render()
			if strings.Contains(out, "\x1b") {
				t.Error("the plain form has escape codes")
			}
			lines := strings.Split(out, "\n")
			for _, y := range ruleRows(m) {
				for x, cell := range []rune(lines[y]) {
					if !strings.ContainsRune("-=+#", cell) {
						t.Fatalf("rule row cell %d is %q\n%s", x, cell, out)
					}
				}
			}
			if strings.ContainsFunc(out, func(r rune) bool { return r >= 0x2500 && r <= 0x257f }) {
				t.Errorf("box drawing in the plain form:\n%s", out)
			}
		})
	}
}

func TestRulesKeepTheScreenIntact(t *testing.T) {
	for _, s := range stackings {
		for _, size := range [][2]int{{20, 8}, {40, 10}, {60, 12}, {100, 30}, {200, 60}} {
			for _, color := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%dx%d/color=%v", s.name, size[0], size[1], color), func(t *testing.T) {
					m := stacked(t, size[0], size[1], color, s.moves...)
					if r := rectOf(m, layout.SlotReader); r.W < readerMinCols && m.width >= readerMinCols || r.H < 1 {
						t.Errorf("reader has %v", r)
					}
					lines := strings.Split(stripSGR(m.Render()), "\n")
					if len(lines) != size[1] {
						t.Fatalf("%d lines, want %d", len(lines), size[1])
					}
					for i, l := range lines {
						if w := cellWidth(l); w > size[0] {
							t.Errorf("row %d is %d cells wide", i, w)
						}
					}
				})
			}
		}
	}
}

func TestRulesGoldens(t *testing.T) {
	var b strings.Builder
	for _, s := range stackings {
		for _, form := range []string{"box", "plain"} {
			for _, tree := range []bool{false, true} {
				m := stacked(t, 60, 20, form == "box", s.moves...)
				if tree {
					m = tkey(t, m, "t")
				}
				fmt.Fprintf(&b, "== %s %s tree-keys=%v\n", s.name, form, tree)
				for _, l := range strings.Split(stripSGR(m.Render()), "\n") {
					fmt.Fprintf(&b, "|%s|\n", l)
				}
			}
		}
	}
	golden(t, "testdata/frame_rules.golden", b.String())
}
