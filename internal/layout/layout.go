package layout

import (
	"errors"
	"fmt"
)

// Slot names a place on the screen that a pane fills.
type Slot int

const (
	SlotReader Slot = iota + 1
	SlotTree
	SlotStats
	SlotKeys

	// SlotRule is the line between two stacked rows. It is a pane of one row
	// that a preset adds, and it may appear many times in a layout.
	SlotRule
)

func (s Slot) String() string {
	switch s {
	case SlotReader:
		return "reader"
	case SlotTree:
		return "tree"
	case SlotStats:
		return "stats"
	case SlotKeys:
		return "keys"
	case SlotRule:
		return "rule"
	}
	return fmt.Sprintf("slot(%d)", int(s))
}

// Axis is the direction a split lays its children out in.
type Axis int

const (
	Row    Axis = iota // children side by side
	Column             // children stacked
)

// Size is a child's share of its split. A positive Fixed is a number of cells;
// otherwise the child is flexible and takes Weight parts (0 counts as 1) of
// what the fixed children leave (weights above 1024 count as 1024).
type Size struct {
	Fixed  int
	Weight int
}

// maxWeight keeps rest*weight in share from overflowing an int on any platform.
const maxWeight = 1 << 10

func (s Size) weight() int {
	return min(max(s.Weight, 1), maxWeight)
}

// Node is a pane when it has no children, and a split of its children otherwise.
type Node struct {
	Slot     Slot
	Axis     Axis
	Children []Node
	Size     Size
	Hidden   bool
}

// Tree is a layout. With Reserve on, a hidden pane keeps its space blank so the
// other panes do not move when it is shown or hidden.
type Tree struct {
	Root    Node
	Reserve bool
}

// Rect is a rectangle of terminal cells.
type Rect struct{ X, Y, W, H int }

// Placement is a shown pane and where it goes.
type Placement struct {
	Slot Slot
	Rect Rect
}

// Layout lists the shown panes in tree order.
type Layout []Placement

// Compute places the panes of the tree on a terminal of w by h cells. The
// panes tile the terminal exactly, except that hidden panes of a reserving
// tree leave their space empty. A shown pane squeezed out of space is still
// placed, with a zero width or height, so callers must skip empty rectangles.
func Compute(t Tree, w, h int) (Layout, error) {
	if err := validate(t.Root); err != nil {
		return nil, fmt.Errorf("compute layout: %w", err)
	}
	if w <= 0 || h <= 0 {
		return nil, nil
	}
	var out Layout
	place(t.Root, Rect{0, 0, w, h}, t.Reserve, &out)
	return out, nil
}

func validate(root Node) error {
	seen := map[Slot]bool{}
	var walk func(Node) error
	walk = func(n Node) error {
		if len(n.Children) > 0 {
			for _, c := range n.Children {
				if err := walk(c); err != nil {
					return err
				}
			}
			return nil
		}
		if n.Slot < SlotReader || n.Slot > SlotRule {
			return fmt.Errorf("pane in %s", n.Slot)
		}
		if n.Slot == SlotRule {
			return nil
		}
		if seen[n.Slot] {
			return fmt.Errorf("%s appears twice", n.Slot)
		}
		seen[n.Slot] = true
		if n.Slot == SlotReader && (n.Hidden || n.Size.Fixed > 0) {
			return errors.New("reader must be shown and flexible")
		}
		return nil
	}
	if err := walk(root); err != nil {
		return err
	}
	if !seen[SlotReader] {
		return errors.New("no reader")
	}
	return nil
}

func participates(n Node, reserve bool) bool {
	if len(n.Children) == 0 {
		return reserve || !n.Hidden
	}
	for _, c := range n.Children {
		if participates(c, reserve) {
			return true
		}
	}
	return false
}

func place(n Node, r Rect, reserve bool, out *Layout) {
	if len(n.Children) == 0 {
		if !n.Hidden {
			*out = append(*out, Placement{n.Slot, r})
		}
		return
	}
	var parts []Node
	var sizes []Size
	for _, c := range n.Children {
		if participates(c, reserve) {
			parts = append(parts, c)
			sizes = append(sizes, c.Size)
		}
	}
	total := r.W
	if n.Axis == Column {
		total = r.H
	}
	offset := 0
	for i, length := range share(total, sizes) {
		child := r
		if n.Axis == Column {
			child.Y, child.H = r.Y+offset, length
		} else {
			child.X, child.W = r.X+offset, length
		}
		offset += length
		place(parts[i], child, reserve, out)
	}
}

// share divides total cells among the sizes so that they add up to total.
func share(total int, sizes []Size) []int {
	lengths := make([]int, len(sizes))
	flex, weights, fixed := 0, 0, 0
	for i, s := range sizes {
		if s.Fixed > 0 {
			lengths[i] = s.Fixed
			fixed += s.Fixed
		} else {
			flex++
			weights += s.weight()
		}
	}
	// Flexible children are kept a cell each; fixed ones give way from the end.
	budget := max(total-flex, 0)
	for i := len(lengths) - 1; i >= 0 && fixed > budget; i-- {
		if sizes[i].Fixed > 0 {
			cut := min(lengths[i], fixed-budget)
			lengths[i] -= cut
			fixed -= cut
		}
	}
	rest := total - fixed
	if flex == 0 {
		lengths[len(lengths)-1] += rest
		return lengths
	}
	given := 0
	for i, s := range sizes {
		if s.Fixed <= 0 {
			lengths[i] = rest * s.weight() / weights
			given += lengths[i]
		}
	}
	for i := 0; given < rest; i++ {
		if sizes[i].Fixed <= 0 {
			lengths[i]++
			given++
		}
	}
	return lengths
}
