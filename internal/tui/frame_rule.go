package tui

import (
	"strings"

	"github.com/charlesrobsampson/osmo/internal/layout"
)

// junctions is the box glyph where a vertical bar meets a rule, by the weight
// of the bar's arm above and below (0 none, 1 light, 2 heavy). Each entry
// lists four glyphs for the weights of the rule's arms left and right:
// light-light, light-heavy, heavy-light, heavy-heavy.
var junctions = [3][3][]rune{
	{nil, []rune("┬┮┭┯"), []rune("┰┲┱┳")},
	{[]rune("┴┶┵┷"), []rune("┼┾┽┿"), []rune("╁╆╅╈")},
	{[]rune("┸┺┹┻"), []rune("╀╄╃╇"), []rune("╂╊╉╋")},
}

// rule draws the line of the rule placed at r, between two stacked rows. It
// is light, and heavy along the focused pane when that pane is above or below
// it, and it joins the bars of the side panes that end or start against it.
// The plain-text path draws - for the body, = along the focused pane, + for a
// junction and # where a heavy bar meets it.
func (m Model) rule(placed layout.Layout, r layout.Rect) string {
	focus := m.focused()
	if m.sideHasKeys() {
		focus = layout.SlotTree
	}
	heavy := make([]bool, r.W)
	up, down := make([]int, r.W), make([]int, r.W)
	for _, p := range placed {
		c := p.Rect
		if p.Slot == layout.SlotRule || c.W <= 0 || c.H <= 0 {
			continue
		}
		above, below := c.Y+c.H == r.Y, c.Y == r.Y+r.H
		if !above && !below {
			continue
		}
		if p.Slot == focus {
			for x := c.X; x < min(c.X+c.W, r.W); x++ {
				heavy[x] = true
			}
		}
		if p.Slot != layout.SlotTree && p.Slot != layout.SlotStats {
			continue
		}
		bar, weight := c.X, 1
		if m.barRight(p.Slot) {
			bar = c.X + c.W - 1
		}
		if p.Slot == layout.SlotTree && m.sideHasKeys() {
			weight = 2
		}
		if above {
			up[bar] = weight
		} else {
			down[bar] = weight
		}
	}

	arm := func(x int) int {
		if heavy[min(max(x, 0), r.W-1)] {
			return 2
		}
		return 1
	}
	var line, run strings.Builder
	runFaint := false
	flush := func() {
		if m.opts.Color && run.Len() > 0 {
			line.WriteString(fg(m.opts.Theme.Frame).Faint(runFaint).Render(run.String()))
		} else {
			line.WriteString(run.String())
		}
		run.Reset()
	}
	for x := range r.W {
		var cell rune
		faint := false
		switch {
		case !m.opts.Color && up[x]+down[x] == 0:
			cell = '-'
			if heavy[x] {
				cell = '='
			}
		case !m.opts.Color && (up[x] == 2 || down[x] == 2):
			cell = '#'
		case !m.opts.Color:
			cell = '+'
		case up[x]+down[x] > 0:
			cell = junctions[up[x]][down[x]][(arm(x-1)-1)*2+arm(x+1)-1]
		case heavy[x]:
			cell = '━'
		default:
			cell, faint = '─', true
		}
		if faint != runFaint {
			flush()
			runFaint = faint
		}
		run.WriteRune(cell)
	}
	flush()
	return line.String()
}
