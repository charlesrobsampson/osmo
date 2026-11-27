package layout

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

var dims = Dims{Tree: 27, Stats: 20, Keys: 2}

func readerIn(t interface{ Fatal(...any) }, l Layout) Rect {
	for _, p := range l {
		if p.Slot == SlotReader {
			return p.Rect
		}
	}
	t.Fatal("no reader")
	return Rect{}
}

func TestPresetOrder(t *testing.T) {
	var names []string
	for _, p := range Presets() {
		names = append(names, p.Name)
	}
	want := []string{"bare", "quiet", "guided", "dash", "cockpit", "pop"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("presets %v, want %v", names, want)
	}
	if i := PresetIndex(DefaultPreset); i != 1 {
		t.Errorf("default preset at %d, want 1", i)
	}
	if PresetIndex("nope") != -1 {
		t.Error("unknown preset found")
	}
}

func TestPresetRects(t *testing.T) {
	tests := []struct {
		name   string
		preset string
		paused bool
		want   Layout
	}{
		{"bare is the reader", "bare", true, Layout{{SlotReader, Rect{0, 0, 80, 20}}}},
		{"quiet is the reader", "quiet", true, Layout{{SlotReader, Rect{0, 0, 80, 20}}}},
		{"guided has keys under", "guided", true,
			Layout{{SlotReader, Rect{0, 0, 80, 18}}, {SlotKeys, Rect{0, 18, 80, 2}}}},
		{"dash has stats right", "dash", true,
			Layout{{SlotReader, Rect{0, 0, 60, 20}}, {SlotStats, Rect{60, 0, 20, 20}}}},
		{"cockpit has all", "cockpit", true,
			Layout{{SlotTree, Rect{0, 0, 27, 18}}, {SlotReader, Rect{27, 0, 33, 18}},
				{SlotStats, Rect{60, 0, 20, 18}}, {SlotKeys, Rect{0, 18, 80, 2}}}},
		{"pop is cockpit when paused", "pop", true,
			Layout{{SlotTree, Rect{0, 0, 27, 18}}, {SlotReader, Rect{27, 0, 33, 18}},
				{SlotStats, Rect{60, 0, 20, 18}}, {SlotKeys, Rect{0, 18, 80, 2}}}},
		{"pop is the reader alone in the same place while flowing", "pop", false,
			Layout{{SlotReader, Rect{27, 0, 33, 18}}}},
	}
	for _, tc := range tests {
		p := Presets()[PresetIndex(tc.preset)]
		got, err := Compute(p.Tree(p.Shown, tc.paused, dims), 80, 20)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestTabbedPresetKeepsKeysInTheStatsSlot(t *testing.T) {
	p := Presets()[PresetIndex("dash")]
	got, err := Compute(p.Tree(Shown{Stats: true, Keys: true}, true, dims), 80, 20)
	if err != nil {
		t.Fatal(err)
	}
	for _, pl := range got {
		if pl.Slot == SlotKeys {
			t.Errorf("tabbed preset placed a keys row: %v", got)
		}
	}
}

func TestPresetTreesHoldProperties(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		p := rapid.SampledFrom(Presets()).Draw(t, "preset")
		s := Shown{rapid.Bool().Draw(t, "tree"), rapid.Bool().Draw(t, "stats"), rapid.Bool().Draw(t, "keys")}
		d := Dims{Tree: rapid.IntRange(1, 40).Draw(t, "t"), Stats: rapid.IntRange(1, 40).Draw(t, "s"), Keys: rapid.IntRange(1, 5).Draw(t, "k")}
		w, h := rapid.IntRange(1, 200).Draw(t, "w"), rapid.IntRange(1, 60).Draw(t, "h")
		flowing, err := Compute(p.Tree(s, false, d), w, h)
		if err != nil {
			t.Fatal(err)
		}
		paused, err := Compute(p.Tree(s, true, d), w, h)
		if err != nil {
			t.Fatal(err)
		}
		if p.Reveal && readerIn(t, flowing) != readerIn(t, paused) {
			t.Fatalf("reader moved on pause: %v then %v", readerIn(t, flowing), readerIn(t, paused))
		}
		cells := make([]int, w*h)
		for _, pl := range paused {
			r := pl.Rect
			if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
				t.Fatalf("%v outside %dx%d", pl, w, h)
			}
			for y := r.Y; y < r.Y+r.H; y++ {
				for x := r.X; x < r.X+r.W; x++ {
					if cells[y*w+x]++; cells[y*w+x] > 1 {
						t.Fatalf("cell %d,%d covered twice in %v", x, y, paused)
					}
				}
			}
		}
	})
}
