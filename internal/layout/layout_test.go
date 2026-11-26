package layout

import (
	"reflect"
	"strings"
	"testing"
)

func pane(s Slot, size Size) Node { return Node{Slot: s, Size: size} }

func hidden(n Node) Node {
	n.Hidden = true
	return n
}

func split(axis Axis, size Size, children ...Node) Node {
	return Node{Axis: axis, Size: size, Children: children}
}

var flex = Size{}

func fixed(n int) Size { return Size{Fixed: n} }

func TestCompute(t *testing.T) {
	tests := []struct {
		name string
		tree Tree
		w, h int
		want Layout
	}{
		{"reader alone", Tree{Root: pane(SlotReader, flex)}, 100, 30,
			Layout{{SlotReader, Rect{0, 0, 100, 30}}}},
		{"tree beside the reader",
			Tree{Root: split(Row, flex, pane(SlotReader, flex), pane(SlotTree, fixed(30)))}, 100, 30,
			Layout{{SlotReader, Rect{0, 0, 70, 30}}, {SlotTree, Rect{70, 0, 30, 30}}}},
		{"keys under reader and tree",
			Tree{Root: split(Column, flex,
				split(Row, flex, pane(SlotReader, flex), pane(SlotTree, fixed(30))),
				pane(SlotKeys, fixed(1)))}, 100, 30,
			Layout{{SlotReader, Rect{0, 0, 70, 29}}, {SlotTree, Rect{70, 0, 30, 29}}, {SlotKeys, Rect{0, 29, 100, 1}}}},
		{"weights share what is left, extra cells go first",
			Tree{Root: split(Row, flex, pane(SlotReader, Size{Weight: 1}), pane(SlotStats, Size{Weight: 2}))}, 100, 10,
			Layout{{SlotReader, Rect{0, 0, 34, 10}}, {SlotStats, Rect{34, 0, 66, 10}}}},
		{"split of fixed panes fills its space with the last",
			Tree{Root: split(Row, flex,
				split(Column, flex, pane(SlotTree, fixed(10)), pane(SlotStats, fixed(5))),
				pane(SlotReader, flex))}, 100, 30,
			Layout{{SlotTree, Rect{0, 0, 50, 10}}, {SlotStats, Rect{0, 10, 50, 20}}, {SlotReader, Rect{50, 0, 50, 30}}}},
		{"hidden pane gives its space back",
			Tree{Root: split(Row, flex, hidden(pane(SlotTree, fixed(30))), pane(SlotReader, flex))}, 100, 30,
			Layout{{SlotReader, Rect{0, 0, 100, 30}}}},
		{"hidden pane keeps its space when reserved",
			Tree{Reserve: true, Root: split(Row, flex, hidden(pane(SlotTree, fixed(30))), pane(SlotReader, flex))}, 100, 30,
			Layout{{SlotReader, Rect{30, 0, 70, 30}}}},
		{"fixed pane yields so the reader keeps a cell",
			Tree{Root: split(Row, flex, pane(SlotReader, flex), pane(SlotTree, fixed(30)))}, 20, 5,
			Layout{{SlotReader, Rect{0, 0, 1, 5}}, {SlotTree, Rect{1, 0, 19, 5}}}},
		{"no width", Tree{Root: pane(SlotReader, flex)}, 0, 30, nil},
		{"negative height", Tree{Root: pane(SlotReader, flex)}, 80, -1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Compute(tt.tree, tt.w, tt.h)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestComputeRejectsBadTrees(t *testing.T) {
	tests := []struct {
		name string
		root Node
		want string
	}{
		{"duplicate slot", split(Row, flex, pane(SlotReader, flex), pane(SlotTree, flex), pane(SlotTree, flex)), "tree appears twice"},
		{"no reader", split(Row, flex, pane(SlotTree, flex), pane(SlotKeys, flex)), "no reader"},
		{"fixed reader", pane(SlotReader, fixed(10)), "reader must be shown and flexible"},
		{"hidden reader", hidden(pane(SlotReader, flex)), "reader must be shown and flexible"},
		{"unknown slot", split(Row, flex, pane(SlotReader, flex), pane(Slot(9), flex)), "pane in slot(9)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Compute(Tree{Root: tt.root}, 80, 24)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestSwap(t *testing.T) {
	build := func() Tree {
		return Tree{Root: split(Row, flex, pane(SlotReader, flex), pane(SlotTree, fixed(30)))}
	}
	tests := []struct {
		name string
		a, b Slot
		want Layout
	}{
		{"panes trade places and keep their sizes", SlotReader, SlotTree,
			Layout{{SlotTree, Rect{0, 0, 30, 10}}, {SlotReader, Rect{30, 0, 70, 10}}}},
		{"slot not in the tree changes nothing", SlotReader, SlotStats,
			Layout{{SlotReader, Rect{0, 0, 70, 10}}, {SlotTree, Rect{70, 0, 30, 10}}}},
		{"same slot changes nothing", SlotTree, SlotTree,
			Layout{{SlotReader, Rect{0, 0, 70, 10}}, {SlotTree, Rect{70, 0, 30, 10}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := build()
			got, err := Compute(Swap(in, tt.a, tt.b), 100, 10)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(in, build()) {
				t.Error("Swap changed the tree it was given")
			}
		})
	}
}
