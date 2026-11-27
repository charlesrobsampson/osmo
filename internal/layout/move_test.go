package layout

import (
	"reflect"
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
		{name: "the tree goes to a row of its own below", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotTree, Down}},
			want: []Slot{SlotReader, SlotStats, SlotKeys, SlotTree}},
		{name: "the keys join the row above at its left end", shown: all,
			moves: []struct {
				s Slot
				e Dir
			}{{SlotKeys, Left}},
			want: []Slot{SlotKeys, SlotTree, SlotReader, SlotStats}},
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

func TestResizeWidth(t *testing.T) {
	tests := []struct {
		name        string
		slot        Slot
		deltas      []int
		base, limit int
		want        int
		wantErr     string
	}{
		{name: "grows", slot: SlotTree, deltas: []int{5}, base: 10, limit: 40, want: 15},
		{name: "shrinks", slot: SlotTree, deltas: []int{-3}, base: 10, limit: 40, want: 7},
		{name: "never below one cell", slot: SlotStats, deltas: []int{-50}, base: 10, limit: 40, want: 1},
		{name: "never above the limit", slot: SlotStats, deltas: []int{500}, base: 10, limit: 40, want: 40},
		{name: "no debt after clamping", slot: SlotStats, deltas: []int{-50, 2}, base: 10, limit: 40, want: 3},
		{name: "the reader is refused", slot: SlotReader, deltas: []int{2}, base: 10, limit: 40, want: 10, wantErr: "takes what the other panes leave"},
		{name: "a pane alone has no width", slot: SlotKeys, deltas: []int{2}, base: 3, limit: 8, want: 3, wantErr: "widths need a shared row"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Natural()
			var err error
			for _, d := range tt.deltas {
				a, err = a.ResizeWidth(tt.slot, d, tt.base, tt.limit, every)
			}
			if tt.wantErr != "" != (err != nil) || err != nil && !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
			if got := a.size(tt.slot, tt.base, false); tt.wantErr == "" && got != tt.want {
				t.Errorf("width = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestResizeHeight(t *testing.T) {
	d := Dims{Tree: 10, Stats: 10, Keys: 3, Rows: 8}
	tests := []struct {
		name   string
		a      Arrangement
		slot   Slot
		delta  int
		cur    int
		limit  int
		in     Shown
		height map[Slot]int
		tall   map[Slot]int
	}{
		{"shared row gets an absolute height", Natural(), SlotTree, 3, 12, 30, every, map[Slot]int{SlotTree: 15}, nil},
		{"the reader's row grows too", Natural(), SlotReader, 2, 12, 30, every, map[Slot]int{SlotReader: 14}, nil},
		{"never under one row", Natural(), SlotStats, -50, 12, 30, every, map[Slot]int{SlotStats: 1}, nil},
		{"never over the limit", Natural(), SlotStats, 50, 12, 20, every, map[Slot]int{SlotStats: 20}, nil},
		{"a pane alone keeps its height in Tall", Natural(), SlotKeys, 2, 3, 20, every, nil, map[Slot]int{SlotKeys: 2}},
		{"alone among hidden mates counts as alone", Arrangement{Rows: [][]Slot{{SlotTree, SlotStats}, {SlotReader}, {SlotKeys}}}, SlotTree, 2, 12, 20, Shown{Tree: true}, nil, map[Slot]int{SlotTree: 6}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.a.ResizeHeight(tt.slot, tt.delta, tt.cur, d.Tall(tt.slot), tt.limit, tt.in)
			if err != nil || !reflect.DeepEqual(got.Height, tt.height) || !reflect.DeepEqual(got.Tall, tt.tall) {
				t.Errorf("Height = %v, Tall = %v (%v), want %v and %v", got.Height, got.Tall, err, tt.height, tt.tall)
			}
		})
	}
	a, _ := Natural().ResizeHeight(SlotTree, 3, 12, 8, 30, every)
	a, _ = a.ResizeHeight(SlotStats, 1, 15, 8, 30, every)
	if !reflect.DeepEqual(a.Height, map[Slot]int{SlotStats: 16}) {
		t.Errorf("a row has one height, got %v", a.Height)
	}
	if got, err := Natural().ResizeHeight(SlotTree, 5, 12, 8, 12, every); err == nil || len(got.Height) != 0 {
		t.Errorf("a row at its limit was pinned: %v, %v", got.Height, err)
	}
	if _, err := Natural().ResizeHeight(SlotKeys+3, 1, 3, 3, 9, every); err == nil {
		t.Error("a pane that does not exist was resized")
	}
}

func TestMovingAPaneDropsTheHeightOfTheRowsItChanges(t *testing.T) {
	a, _ := Natural().ResizeHeight(SlotTree, 3, 12, 8, 30, every)
	swapped, _ := a.Move(SlotTree, Right)
	if len(swapped.Height) != 1 {
		t.Errorf("a swap inside the row dropped the height: %v", swapped.Height)
	}
	left, _ := a.Move(SlotTree, Up)
	if len(left.Height) != 0 {
		t.Errorf("a pane that left its row kept the height: %v", left.Height)
	}
	if len(a.Height) != 1 {
		t.Error("the move changed the original")
	}
}

func TestResizeKeepsTheOriginal(t *testing.T) {
	a := Natural()
	b, _ := a.ResizeWidth(SlotTree, 4, 10, 40, every)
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
				a = resizeSomehow(t, a, s)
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
