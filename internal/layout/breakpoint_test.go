package layout

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

func stackedTree() Tree {
	return Tree{Root: Node{Axis: Column, Children: []Node{{Slot: SlotReader}, {Slot: SlotStats, Size: Size{Fixed: 4}}}}}
}

func testSet() Set {
	cockpit := Preset{Shown: Shown{Tree: true, Stats: true, Keys: true}}.Tree(Shown{Tree: true, Stats: true, Keys: true}, true, dims)
	dash := Preset{Shown: Shown{Stats: true}}.Tree(Shown{Stats: true}, true, dims)
	return Set{
		"cockpit": {Tree: cockpit, Fallback: &Breakpoint{Under: Limit{Width: 100}, Use: "dash"}},
		"dash":    {Tree: dash, Fallback: &Breakpoint{Under: Limit{Width: 60, Height: 10}, Use: "stacked"}},
		"stacked": {Tree: stackedTree()},
	}
}

func TestResolve(t *testing.T) {
	tests := []struct {
		name string
		w, h int
		want string
	}{
		{"wide keeps the layout", 120, 30, "cockpit"},
		{"width at the limit keeps it", 100, 30, "cockpit"},
		{"one under the limit falls back", 99, 30, "dash"},
		{"width at the second limit keeps dash", 60, 30, "dash"},
		{"one under the second limit chains on", 59, 30, "stacked"},
		{"height at the limit keeps dash", 99, 10, "dash"},
		{"one under the height limit chains on", 99, 9, "stacked"},
		{"narrow skips straight down the chain", 40, 30, "stacked"},
		{"no size falls all the way", 0, 0, "stacked"},
	}
	set := testSet()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tree, got, err := Resolve(set, "cockpit", tc.w, tc.h)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("resolved %q, want %q", got, tc.want)
			}
			if !reflect.DeepEqual(tree, set[got].Tree) {
				t.Errorf("tree is not the one named %q", got)
			}
		})
	}
}

func TestResolveZeroLimitNeverTriggers(t *testing.T) {
	set := Set{
		"a": {Tree: stackedTree(), Fallback: &Breakpoint{Under: Limit{Height: 5}, Use: "b"}},
		"b": {Tree: stackedTree()},
	}
	if _, got, _ := Resolve(set, "a", 1, 5); got != "a" {
		t.Errorf("width has no limit but resolved %q", got)
	}
	if _, got, _ := Resolve(set, "a", 1, 4); got != "b" {
		t.Errorf("height under limit resolved %q", got)
	}
	if _, got, _ := Resolve(set, "a", -1, 10); got != "a" {
		t.Errorf("negative width with no width limit resolved %q", got)
	}
}

func TestResolveErrors(t *testing.T) {
	tests := []struct {
		name  string
		set   Set
		start string
	}{
		{"self loop", Set{"a": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "a"}}}, "a"},
		{"two loop", Set{
			"a": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "b"}},
			"b": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "a"}}}, "a"},
		{"loop after a tail", Set{
			"a": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "b"}},
			"b": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "c"}},
			"c": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "b"}}}, "a"},
		{"unknown fallback", Set{"a": {Fallback: &Breakpoint{Under: Limit{Width: 999}, Use: "zzz"}}}, "a"},
		{"unknown start", Set{"a": {}}, "zzz"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Resolve(tc.set, tc.start, 10, 10); err == nil {
				t.Error("no error")
			}
		})
	}
}

func TestResolveLoopOnlyMattersWhenWalked(t *testing.T) {
	set := Set{"a": {Tree: stackedTree(), Fallback: &Breakpoint{Under: Limit{Width: 50}, Use: "a"}}}
	if _, got, err := Resolve(set, "a", 80, 24); err != nil || got != "a" {
		t.Errorf("got %q, %v; a loop that is not walked is harmless", got, err)
	}
}

func TestNarrowTerminalGetsStackedLayout(t *testing.T) {
	tree, name, err := Resolve(testSet(), "cockpit", 50, 24)
	if err != nil || name != "stacked" {
		t.Fatalf("resolved %q, %v", name, err)
	}
	got, err := Compute(tree, 50, 24)
	if err != nil {
		t.Fatal(err)
	}
	want := Layout{{SlotReader, Rect{0, 0, 50, 20}}, {SlotStats, Rect{0, 20, 50, 4}}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResolveProperty(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		names := []string{"a", "b", "c", "d"}
		set := Set{}
		for i, n := range names[:rapid.IntRange(1, 4).Draw(t, "count")] {
			e := Entry{Tree: Tree{Root: Node{Slot: SlotReader, Size: Size{Weight: i + 1}}}}
			if rapid.Bool().Draw(t, "has-fallback") {
				e.Fallback = &Breakpoint{
					Under: Limit{Width: rapid.IntRange(0, 100).Draw(t, "uw"), Height: rapid.IntRange(0, 40).Draw(t, "uh")},
					Use:   rapid.SampledFrom(names).Draw(t, "use"),
				}
			}
			set[n] = e
		}
		w, h := rapid.IntRange(-5, 120).Draw(t, "w"), rapid.IntRange(-5, 50).Draw(t, "h")
		tree, got, err := Resolve(set, "a", w, h)
		if err != nil {
			return
		}
		if !reflect.DeepEqual(tree, set[got].Tree) {
			t.Fatalf("tree is not the one named %q", got)
		}
		fb := set[got].Fallback
		if fb != nil && ((fb.Under.Width > 0 && w < fb.Under.Width) || (fb.Under.Height > 0 && h < fb.Under.Height)) {
			t.Fatalf("resolved %q whose breakpoint still triggers at %dx%d", got, w, h)
		}
	})
}
