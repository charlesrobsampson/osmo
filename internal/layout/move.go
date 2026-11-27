package layout

import (
	"fmt"
	"maps"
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
	// Rows lists the rows of panes from top to bottom, and the panes of each
	// row from left to right. Each pane is in exactly one row, and no row is
	// empty. A pane alone in its row takes the full width.
	Rows [][]Slot

	// Grow is the cells added to the width a preset gives a pane that shares
	// its row. Panes with no entry are as the preset has them.
	Grow map[Slot]int

	// Tall is the cells added to the height of a pane alone in its row. A pane
	// with no entry, other than the keys, shares the height with the other rows.
	Tall map[Slot]int

	// Height is the height in cells of a row that a pane resized: a row that
	// has other panes shown, or the reader's row. A row has one entry, under
	// the pane that was resized; without one it shares the height.
	Height map[Slot]int
}

// Natural is the arrangement of the presets: tree, reader and stats from left
// to right, with the keys row below.
func Natural() Arrangement {
	return Arrangement{Rows: [][]Slot{{SlotTree, SlotReader, SlotStats}, {SlotKeys}}}
}

// Clone is a copy that shares nothing with a.
func (a Arrangement) Clone() Arrangement {
	rows := make([][]Slot, len(a.Rows))
	for i, r := range a.Rows {
		rows[i] = slices.Clone(r)
	}
	a.Rows, a.Grow, a.Tall, a.Height = rows, maps.Clone(a.Grow), maps.Clone(a.Tall), maps.Clone(a.Height)
	return a
}

func (a Arrangement) find(s Slot) (row, col int) {
	for row, r := range a.Rows {
		if col := slices.Index(r, s); col >= 0 {
			return row, col
		}
	}
	return -1, -1
}

// every is the Shown that has every pane, for arrangements judged as if
// nothing were hidden.
var every = Shown{Tree: true, Stats: true, Keys: true}

func (s Shown) has(p Slot) bool {
	switch p {
	case SlotTree:
		return s.Tree
	case SlotStats:
		return s.Stats
	case SlotKeys:
		return s.Keys
	}
	return true
}

// alone says whether no other pane of s's row is shown.
func (a Arrangement) alone(s Slot, in Shown) bool {
	row, _ := a.find(s)
	return row >= 0 && !slices.ContainsFunc(a.Rows[row], func(p Slot) bool { return p != s && in.has(p) })
}

// Alone says whether the pane s has a row to itself.
func (a Arrangement) Alone(s Slot) bool { return a.AloneShown(s, every) }

// AloneShown says whether the pane s is drawn alone in its row because no
// other pane of the row is shown.
func (a Arrangement) AloneShown(s Slot, in Shown) bool { return a.alone(s, in) }

// Move puts the pane in s at the edge e. Up and Down give it a row of its own
// at the top or bottom of the screen. Left and Right put it at that end of its
// row, in the place of the pane there, which takes the place s leaves; a pane
// that is alone joins the row above it (the one below, for the top row) at
// that end instead. Moves that change nothing are refused with the reason.
func (a Arrangement) Move(s Slot, e Dir) (Arrangement, error) { return a.MoveShown(s, e, every) }

// MoveShown is Move judging rows by the panes in that are shown: a pane whose
// row mates are all hidden is alone, and it swaps with the shown pane at the
// end of its row, not a hidden one.
func (a Arrangement) MoveShown(s Slot, e Dir, in Shown) (Arrangement, error) {
	row, col := a.find(s)
	switch {
	case s < SlotReader || s > SlotKeys || row < 0:
		return a, fmt.Errorf("no pane %s", s)
	case e < Left || e > Down:
		return a, fmt.Errorf("no edge %s", e)
	}
	rows := a.Clone().Rows
	alone := a.alone(s, in)
	showsPane := func(r int) bool {
		return r != row && slices.ContainsFunc(rows[r], in.has)
	}
	switch {
	case e == Up || e == Down:
		top := e == Up
		others := rows[row+1:]
		if top {
			others = rows[:row]
		}
		beyond := slices.ContainsFunc(others, func(r []Slot) bool { return slices.ContainsFunc(r, in.has) })
		if alone && !beyond {
			return a, fmt.Errorf("%s is already %s the other panes", s, map[bool]string{true: "above", false: "below"}[top])
		}
		rows[row] = slices.Delete(rows[row], col, col+1)
		if len(rows[row]) == 0 {
			rows = slices.Delete(rows, row, row+1)
		}
		if top {
			rows = slices.Insert(rows, 0, []Slot{s})
		} else {
			rows = append(rows, []Slot{s})
		}
	case !alone:
		edge := slices.IndexFunc(rows[row], in.has)
		if e == Right {
			reversed := slices.Clone(rows[row])
			slices.Reverse(reversed)
			edge = len(reversed) - 1 - slices.IndexFunc(reversed, in.has)
		}
		if col == edge {
			return a, fmt.Errorf("%s is already at the %s edge", s, e)
		}
		rows[row][col], rows[row][edge] = rows[row][edge], s
	default:
		into := -1
		for r := row - 1; r >= 0 && into < 0; r-- {
			if showsPane(r) {
				into = r
			}
		}
		for r := row + 1; r < len(rows) && into < 0; r++ {
			if showsPane(r) {
				into = r
			}
		}
		if into < 0 {
			return a, fmt.Errorf("%s has no row to join", s)
		}
		rows[row] = slices.Delete(rows[row], col, col+1)
		if e == Left {
			rows[into] = slices.Insert(rows[into], 0, s)
		} else {
			rows[into] = append(rows[into], s)
		}
		if len(rows[row]) == 0 {
			rows = slices.Delete(rows, row, row+1)
		}
	}
	// A height belongs to the row as it was, so it goes when the row's panes change.
	before, after := a.mates(), Arrangement{Rows: rows}.mates()
	a.Height = maps.Clone(a.Height)
	maps.DeleteFunc(a.Height, func(p Slot, _ int) bool { return before[p] != after[p] })
	a.Rows = rows
	return a, nil
}

// mates says, for each pane, which panes share its row.
func (a Arrangement) mates() map[Slot]string {
	out := map[Slot]string{}
	for _, row := range a.Rows {
		key := fmt.Sprint(slices.Sorted(slices.Values(row)))
		for _, s := range row {
			out[s] = key
		}
	}
	return out
}

// grown is the map m with one entry set.
func grown(m map[Slot]int, s Slot, cells int) map[Slot]int {
	out := make(map[Slot]int, len(m)+1)
	for k, v := range m {
		out[k] = v
	}
	out[s] = cells
	return out
}

// ResizeWidth makes the pane s delta cells wider, or narrower for a negative
// delta. base is the width the preset gives it and limit the most it may take.
// Only a pane that shares its row (by the panes in that are shown) has a width;
// the reader takes what the others leave.
func (a Arrangement) ResizeWidth(s Slot, delta, base, limit int, in Shown) (Arrangement, error) {
	switch {
	case s == SlotReader:
		return a, fmt.Errorf("the reader takes what the other panes leave; resize one of them")
	case s < SlotReader || s > SlotKeys:
		return a, fmt.Errorf("no pane %s", s)
	case a.alone(s, in):
		return a, fmt.Errorf("%s is alone in its row, which takes the full width; widths need a shared row", s)
	}
	a.Grow = grown(a.Grow, s, min(max(a.size(s, base, false)+delta, 1), max(limit, 1))-base)
	return a, nil
}

// ResizeHeight makes the row of the pane s delta cells taller, or shorter for
// a negative delta. current is the height the row has now, base the height the
// preset gives a pane alone in its row, and limit the most the row may take.
// The reader cannot be resized, but its row can be made taller.
func (a Arrangement) ResizeHeight(s Slot, delta, current, base, limit int, in Shown) (Arrangement, error) {
	row, _ := a.find(s)
	if s < SlotReader || s > SlotKeys || row < 0 {
		return a, fmt.Errorf("no pane %s", s)
	}
	size := min(max(current+delta, 1), max(limit, 1))
	if size == current {
		return a, fmt.Errorf("%s row stays %d tall: no room to change it", s, current)
	}
	a.Height = maps.Clone(a.Height)
	for _, p := range a.Rows[row] {
		delete(a.Height, p)
	}
	if a.alone(s, in) && s != SlotReader {
		a.Tall = grown(a.Tall, s, size-base)
		return a, nil
	}
	if a.Height == nil {
		a.Height = map[Slot]int{}
	}
	a.Height[s] = size
	return a, nil
}

// Size is the cells of the pane s given its preset size: its height when it
// is alone in its row, its width otherwise.
func (a Arrangement) Size(s Slot, base int) int { return a.size(s, base, a.Alone(s)) }

// SizeShown is Size judging whether the pane is alone by the panes in that are shown.
func (a Arrangement) SizeShown(s Slot, base int, in Shown) int {
	return a.size(s, base, a.alone(s, in))
}

func (a Arrangement) size(s Slot, base int, alone bool) int {
	if alone {
		return max(base+a.Tall[s], 1)
	}
	return max(base+a.Grow[s], 1)
}

// rowHeight is the fixed height of a row of the panes present, or 0 when the
// row shares the height with the others.
func (a Arrangement) rowHeight(present []Slot, d Dims) int {
	for _, s := range present {
		if h := a.Height[s]; h > 0 {
			return h
		}
	}
	switch only := present[0]; {
	case len(present) > 1 || only == SlotReader:
	case only == SlotKeys:
		return a.size(only, d.Keys, true)
	case a.Tall[only] != 0:
		return a.size(only, d.Tall(only), true)
	}
	return 0
}

// RowHeight is the fixed height of the row of the pane s when the panes in are
// shown, or 0 when the row shares the height with the other rows.
func (a Arrangement) RowHeight(s Slot, d Dims, in Shown) int {
	row, _ := a.find(s)
	if row < 0 {
		return 0
	}
	present := slices.DeleteFunc(slices.Clone(a.Rows[row]), func(p Slot) bool { return !in.has(p) })
	if len(present) == 0 {
		return 0
	}
	return a.rowHeight(present, d)
}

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
		if p.Slot == from || p.Slot == SlotRule || c.W <= 0 || c.H <= 0 {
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
