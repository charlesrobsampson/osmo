package layout

import (
	"fmt"
	"slices"
)

// Dir is a side of the screen, or the way to look for a neighbour.
type Dir int

const (
	Left Dir = iota + 1
	Right
	Up
	Down
)

func (d Dir) String() string {
	switch d {
	case Left:
		return "left"
	case Right:
		return "right"
	case Up:
		return "up"
	case Down:
		return "down"
	}
	return fmt.Sprintf("dir(%d)", int(d))
}

// Arrangement is how the reader has moved and resized panes away from the
// preset. Every pane has a place whether it is shown or not, so a pane that
// is brought back appears where it was put. The zero value is not valid:
// start from Natural.
type Arrangement struct {
	// Row lists the panes of the row left to right. It always holds the
	// reader, the tree and the stats once each.
	Row [3]Slot

	// KeysTop puts the keys row above the row of panes instead of below.
	KeysTop bool

	// Grow is the cells added to the size a preset gives a pane. Panes with
	// no entry are as the preset has them.
	Grow map[Slot]int
}

// Natural is the arrangement of the presets: tree, reader and stats from left
// to right, with the keys below.
func Natural() Arrangement {
	return Arrangement{Row: [3]Slot{SlotTree, SlotReader, SlotStats}}
}

// Move puts the pane in s at the edge e, in the place of the pane there, which
// takes the place s leaves. The tree, stats and reader move along the row
// (Left and Right); the keys row moves above or below it (Up and Down). Other
// moves are refused with the reason.
func (a Arrangement) Move(s Slot, e Dir) (Arrangement, error) {
	switch {
	case s == SlotKeys && (e == Left || e == Right):
		return a, fmt.Errorf("keys stays above or below the panes; try up or down")
	case s == SlotKeys && a.KeysTop == (e == Up):
		return a, fmt.Errorf("keys is already %s the panes", map[bool]string{true: "above", false: "below"}[a.KeysTop])
	case s == SlotKeys:
		a.KeysTop = e == Up
		return a, nil
	case s < SlotReader || s > SlotStats:
		return a, fmt.Errorf("no pane %s", s)
	case s == SlotReader && (e == Up || e == Down):
		return a, fmt.Errorf("the reader cannot move above or below; try left or right")
	case e == Up || e == Down:
		return a, fmt.Errorf("%s stays beside the reader; try left or right", s)
	case e != Left && e != Right:
		return a, fmt.Errorf("no edge %s", e)
	}
	edge := 0
	if e == Right {
		edge = len(a.Row) - 1
	}
	at := slices.Index(a.Row[:], s)
	if at == edge {
		return a, fmt.Errorf("%s is already at the %s edge", s, e)
	}
	a.Row[at], a.Row[edge] = a.Row[edge], s
	return a, nil
}

// Resize makes the pane s delta cells bigger, or smaller for a negative delta.
// base is the size the preset gives it and limit the most it may take. The
// reader takes what the others leave, so it is refused.
func (a Arrangement) Resize(s Slot, delta, base, limit int) (Arrangement, error) {
	if s == SlotReader {
		return a, fmt.Errorf("the reader takes what the other panes leave; resize one of them")
	}
	if s < SlotReader || s > SlotKeys {
		return a, fmt.Errorf("no pane %s", s)
	}
	size := min(max(base+a.Grow[s]+delta, 1), max(limit, 1))
	grow := make(map[Slot]int, len(a.Grow)+1)
	for k, v := range a.Grow {
		grow[k] = v
	}
	grow[s] = size - base
	a.Grow = grow
	return a, nil
}

// Size is the cells of the pane s given its preset size.
func (a Arrangement) Size(s Slot, base int) int { return max(base+a.Grow[s], 1) }

// Focus is the shown pane nearest to from in direction d, from itself when
// there is none. Panes without room are not candidates.
func Focus(l Layout, from Slot, d Dir) Slot {
	i := slices.IndexFunc(l, func(p Placement) bool { return p.Slot == from })
	if i < 0 {
		return from
	}
	r := l[i].Rect
	best, gap := from, -1
	for _, p := range l {
		c := p.Rect
		if p.Slot == from || c.W <= 0 || c.H <= 0 {
			continue
		}
		var g int
		var across bool
		switch d {
		case Left:
			g, across = r.X-(c.X+c.W), c.Y < r.Y+r.H && r.Y < c.Y+c.H
		case Right:
			g, across = c.X-(r.X+r.W), c.Y < r.Y+r.H && r.Y < c.Y+c.H
		case Up:
			g, across = r.Y-(c.Y+c.H), c.X < r.X+r.W && r.X < c.X+c.W
		case Down:
			g, across = c.Y-(r.Y+r.H), c.X < r.X+r.W && r.X < c.X+c.W
		}
		if across && g >= 0 && (gap < 0 || g < gap) {
			best, gap = p.Slot, g
		}
	}
	return best
}
