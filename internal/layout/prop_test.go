package layout

import (
	"testing"

	"pgregory.net/rapid"
)

func genSize(t *rapid.T, label string) Size {
	if rapid.Bool().Draw(t, label+"-fixed") {
		return Size{Fixed: rapid.IntRange(1, 40).Draw(t, label+"-cells")}
	}
	return Size{Weight: rapid.IntRange(1, 4).Draw(t, label+"-weight")}
}

// genNode builds a random tree over the given panes, in the given order.
func genNode(t *rapid.T, panes []Node, depth int) Node {
	if len(panes) == 1 {
		return panes[0]
	}
	n := Node{Axis: rapid.SampledFrom([]Axis{Row, Column}).Draw(t, "axis")}
	for len(panes) > 0 {
		take := rapid.IntRange(1, len(panes)).Draw(t, "group")
		if depth == 0 {
			take = 1
		}
		if take == len(panes) && len(n.Children) == 0 && len(panes) > 1 {
			take = len(panes) - 1
		}
		child := genNode(t, panes[:take], depth-1)
		if len(panes[:take]) > 1 {
			child.Size = genSize(t, "split")
		}
		n.Children = append(n.Children, child)
		panes = panes[take:]
	}
	return n
}

func genTree() *rapid.Generator[Tree] {
	return rapid.Custom(func(t *rapid.T) Tree {
		slots := rapid.Permutation([]Slot{SlotReader, SlotTree, SlotStats, SlotKeys}).Draw(t, "order")
		slots = slots[:rapid.IntRange(1, 4).Draw(t, "count")]
		hasReader := false
		for _, s := range slots {
			hasReader = hasReader || s == SlotReader
		}
		if !hasReader {
			slots[0] = SlotReader
		}
		panes := make([]Node, len(slots))
		for i, s := range slots {
			panes[i] = Node{Slot: s, Hidden: s != SlotReader && rapid.Bool().Draw(t, "hidden")}
			if s != SlotReader {
				panes[i].Size = genSize(t, "pane")
			}
		}
		return Tree{Root: genNode(t, panes, 3), Reserve: rapid.Bool().Draw(t, "reserve")}
	})
}

func overlaps(a, b Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

func TestPropRectanglesFitAndNeverOverlap(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		tree := genTree().Draw(t, "tree")
		w, h := rapid.IntRange(-2, 200).Draw(t, "w"), rapid.IntRange(-2, 80).Draw(t, "h")
		l, err := Compute(tree, w, h)
		if err != nil {
			t.Fatal(err)
		}
		area := 0
		for i, p := range l {
			r := p.Rect
			if r.X < 0 || r.Y < 0 || r.W < 0 || r.H < 0 || r.X+r.W > w || r.Y+r.H > h {
				t.Fatalf("%s %v outside %dx%d", p.Slot, r, w, h)
			}
			area += r.W * r.H
			for _, q := range l[i+1:] {
				if overlaps(r, q.Rect) {
					t.Fatalf("%s %v overlaps %s %v", p.Slot, r, q.Slot, q.Rect)
				}
			}
		}
		if !tree.Reserve && w > 0 && h > 0 && area != w*h {
			t.Fatalf("panes cover %d cells of %d", area, w*h)
		}
	})
}

func readerRect(t *rapid.T, tree Tree, w, h int) Rect {
	l, err := Compute(tree, w, h)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range l {
		if p.Slot == SlotReader {
			return p.Rect
		}
	}
	t.Fatal("reader not placed")
	return Rect{}
}

func setHidden(n Node, hide func(Slot) bool) Node {
	if len(n.Children) == 0 {
		if n.Slot != SlotReader {
			n.Hidden = hide(n.Slot)
		}
		return n
	}
	children := make([]Node, len(n.Children))
	for i, c := range n.Children {
		children[i] = setHidden(c, hide)
	}
	n.Children = children
	return n
}

func TestPropHidingDoesNotMoveReaderWhenReserved(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		tree := genTree().Draw(t, "tree")
		tree.Reserve = true
		w, h := rapid.IntRange(1, 200).Draw(t, "w"), rapid.IntRange(1, 80).Draw(t, "h")
		shown := setHidden(tree.Root, func(Slot) bool { return false })
		allHidden := setHidden(tree.Root, func(Slot) bool { return true })
		someHidden := setHidden(tree.Root, func(s Slot) bool { return int(s)%2 == 0 })
		want := readerRect(t, Tree{Root: shown, Reserve: true}, w, h)
		for _, root := range []Node{allHidden, someHidden, tree.Root} {
			if got := readerRect(t, Tree{Root: root, Reserve: true}, w, h); got != want {
				t.Fatalf("reader moved from %v to %v", want, got)
			}
		}
	})
}

func TestPropSwap(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		tree := genTree().Draw(t, "tree")
		a := rapid.SampledFrom([]Slot{SlotReader, SlotTree, SlotStats, SlotKeys}).Draw(t, "a")
		b := rapid.SampledFrom([]Slot{SlotReader, SlotTree, SlotStats, SlotKeys}).Draw(t, "b")
		w, h := rapid.IntRange(1, 200).Draw(t, "w"), rapid.IntRange(1, 80).Draw(t, "h")
		before, err := Compute(tree, w, h)
		if err != nil {
			t.Fatal(err)
		}
		swapped := Swap(tree, a, b)
		if _, err := Compute(swapped, w, h); err != nil {
			t.Fatalf("swapped tree invalid: %v", err)
		}
		after, err := Compute(Swap(swapped, a, b), w, h)
		if err != nil {
			t.Fatal(err)
		}
		if len(before) != len(after) {
			t.Fatalf("swapping twice changed %v into %v", before, after)
		}
		for i := range before {
			if before[i] != after[i] {
				t.Fatalf("swapping twice changed %v into %v", before, after)
			}
		}
	})
}
