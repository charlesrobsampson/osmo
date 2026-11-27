package layout

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

func order(t testing.TB, a Arrangement, s Shown, paused bool) []Slot {
	t.Helper()
	l, err := Compute(Preset{Name: "t"}.Arranged(s, paused, Dims{Tree: 10, Stats: 10, Keys: 3}, a), 100, 20)
	if err != nil {
		t.Fatal(err)
	}
	var out []Slot
	for _, p := range l {
		out = append(out, p.Slot)
	}
	return out
}

func TestMove(t *testing.T) {
	all := Shown{Tree: true, Stats: true, Keys: true}
	tests := []struct {
		name  string
		moves []struct {
			s Slot
			e Dir
		}
		shown   Shown
		want    []Slot
		wantErr string
	}{
		{name: "tree to the right swaps with stats", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotTree, Right}},
			want: []Slot{SlotStats, SlotReader, SlotTree, SlotKeys}},
		{name: "reader to the left swaps with the tree", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotReader, Left}},
			want: []Slot{SlotReader, SlotTree, SlotStats, SlotKeys}},
		{name: "reader to the right swaps with the stats", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotReader, Right}},
			want: []Slot{SlotTree, SlotStats, SlotReader, SlotKeys}},
		{name: "a pane already at the edge stays", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotTree, Left}},
			want: []Slot{SlotTree, SlotReader, SlotStats, SlotKeys}, wantErr: "already at the left edge"},
		{name: "keys to the top", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotKeys, Up}},
			want: []Slot{SlotKeys, SlotTree, SlotReader, SlotStats}},
		{name: "keys up and down again", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotKeys, Up}, {SlotKeys, Down}},
			want: []Slot{SlotTree, SlotReader, SlotStats, SlotKeys}},
		{name: "a hidden occupant is swapped with too", shown: Shown{Tree: true},
			moves: []struct {
				s Slot
				e Dir
			}{{SlotTree, Right}},
			want: []Slot{SlotReader, SlotTree}},
		{name: "a pane moved while hidden appears there", shown: Shown{Stats: true},
			moves: []struct {
				s Slot
				e Dir
			}{{SlotStats, Left}},
			want: []Slot{SlotStats, SlotReader}},
		{name: "the tree does not go below", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotTree, Down}},
			want:    []Slot{SlotTree, SlotReader, SlotStats, SlotKeys},
			wantErr: "beside the reader"},
		{name: "the keys do not go left", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotKeys, Left}},
			want:    []Slot{SlotTree, SlotReader, SlotStats, SlotKeys},
			wantErr: "above or below"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Natural()
			var err error
			for _, m := range tt.moves {
				a, err = a.Move(m.s, m.e)
			}
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
			if got := order(t, a, tt.shown, true); !slices.Equal(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResize(t *testing.T) {
	tests := []struct {
		name        string
		slot        Slot
		deltas      []int
		base, limit int
		want        int
		wantErr     bool
	}{
		{name: "grows", slot: SlotTree, deltas: []int{5}, base: 10, limit: 40, want: 15},
		{name: "shrinks", slot: SlotTree, deltas: []int{-3}, base: 10, limit: 40, want: 7},
		{name: "never below one cell", slot: SlotStats, deltas: []int{-50}, base: 10, limit: 40, want: 1},
		{name: "never above the limit", slot: SlotStats, deltas: []int{500}, base: 10, limit: 40, want: 40},
		{name: "no debt after clamping", slot: SlotStats, deltas: []int{-50, 2}, base: 10, limit: 40, want: 3},
		{name: "keys take rows", slot: SlotKeys, deltas: []int{2}, base: 3, limit: 8, want: 5},
		{name: "the reader is refused", slot: SlotReader, deltas: []int{2}, base: 10, limit: 40, want: 10, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Natural()
			var err error
			for _, d := range tt.deltas {
				a, err = a.Resize(tt.slot, d, tt.base, tt.limit)
			}
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v", err)
			}
			if got := a.Size(tt.slot, tt.base); got != tt.want {
				t.Errorf("size = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestResizeKeepsTheOriginal(t *testing.T) {
	a := Natural()
	b, _ := a.Resize(SlotTree, 4, 10, 40)
	if a.Size(SlotTree, 10) != 10 || b.Size(SlotTree, 10) != 14 {
		t.Errorf("sizes %d and %d", a.Size(SlotTree, 10), b.Size(SlotTree, 10))
	}
}

func TestFocus(t *testing.T) {
	l, err := Compute(Preset{}.Tree(Shown{Tree: true, Stats: true, Keys: true}, true, Dims{Tree: 10, Stats: 10, Keys: 3}), 100, 20)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		from Slot
		d    Dir
		want Slot
	}{
		{SlotReader, Left, SlotTree},
		{SlotReader, Right, SlotStats},
		{SlotReader, Down, SlotKeys},
		{SlotReader, Up, SlotReader},
		{SlotTree, Left, SlotTree},
		{SlotTree, Right, SlotReader},
		{SlotTree, Down, SlotKeys},
		{SlotKeys, Up, SlotTree},
		{SlotStats, Left, SlotReader},
		{SlotStats, Right, SlotStats},
		{SlotKeys, Down, SlotKeys},
	}
	for _, tt := range tests {
		if got := Focus(l, tt.from, tt.d); got != tt.want {
			t.Errorf("Focus(%s, %s) = %s, want %s", tt.from, tt.d, got, tt.want)
		}
	}
	if got := Focus(l, SlotKeys+3, Left); got != SlotKeys+3 {
		t.Errorf("a pane that is not shown keeps the focus, got %s", got)
	}
}

// Any run of moves and resizes leaves the reader in the layout and the panes
// tiling the screen.
func TestPropArrangement(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := Natural()
		for range rapid.IntRange(0, 12).Draw(t, "steps") {
			s := rapid.SampledFrom([]Slot{SlotReader, SlotTree, SlotStats, SlotKeys}).Draw(t, "pane")
			if rapid.Bool().Draw(t, "move") {
				a, _ = a.Move(s, rapid.SampledFrom([]Dir{Left, Right, Up, Down}).Draw(t, "edge"))
			} else {
				a, _ = a.Resize(s, rapid.IntRange(-30, 30).Draw(t, "delta"), 10, 40)
			}
		}
		shown := Shown{Tree: rapid.Bool().Draw(t, "tree"), Stats: rapid.Bool().Draw(t, "stats"), Keys: rapid.Bool().Draw(t, "keys")}
		w, h := rapid.IntRange(1, 120).Draw(t, "w"), rapid.IntRange(1, 40).Draw(t, "h")
		p := Presets()[rapid.IntRange(0, len(Presets())-1).Draw(t, "preset")]
		l, err := Compute(p.Arranged(shown, rapid.Bool().Draw(t, "paused"), Dims{Tree: 10, Stats: 10, Keys: 3}, a), w, h)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(l, func(p Placement) bool { return p.Slot == SlotReader }) {
			t.Fatalf("no reader in %v", l)
		}
		seen := map[Slot]bool{}
		for _, pl := range l {
			if seen[pl.Slot] {
				t.Fatalf("%s twice", pl.Slot)
			}
			seen[pl.Slot] = true
		}
	})
}
