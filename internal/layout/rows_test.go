package layout

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

var allShown = Shown{Tree: true, Stats: true, Keys: true}

func rowsOf(slots ...[]Slot) [][]Slot { return slots }

func TestMoveEveryPaneEveryWay(t *testing.T) {
	T, R, S, K := SlotTree, SlotReader, SlotStats, SlotKeys
	tests := []struct {
		pane    Slot
		dir     Dir
		want    [][]Slot
		wantErr string
	}{
		{T, Left, nil, "already at the left edge"},
		{T, Right, rowsOf([]Slot{S, R, T}, []Slot{K}), ""},
		{T, Up, rowsOf([]Slot{T}, []Slot{R, S}, []Slot{K}), ""},
		{T, Down, rowsOf([]Slot{R, S}, []Slot{K}, []Slot{T}), ""},
		{R, Left, rowsOf([]Slot{R, T, S}, []Slot{K}), ""},
		{R, Right, rowsOf([]Slot{T, S, R}, []Slot{K}), ""},
		{R, Up, rowsOf([]Slot{R}, []Slot{T, S}, []Slot{K}), ""},
		{R, Down, rowsOf([]Slot{T, S}, []Slot{K}, []Slot{R}), ""},
		{S, Left, rowsOf([]Slot{S, R, T}, []Slot{K}), ""},
		{S, Right, nil, "already at the right edge"},
		{S, Up, rowsOf([]Slot{S}, []Slot{T, R}, []Slot{K}), ""},
		{S, Down, rowsOf([]Slot{T, R}, []Slot{K}, []Slot{S}), ""},
		{K, Left, rowsOf([]Slot{K, T, R, S}), ""},
		{K, Right, rowsOf([]Slot{T, R, S, K}), ""},
		{K, Up, rowsOf([]Slot{K}, []Slot{T, R, S}), ""},
		{K, Down, nil, "already below the other panes"},
	}
	for _, tt := range tests {
		t.Run(tt.pane.String()+" "+tt.dir.String(), func(t *testing.T) {
			got, err := Natural().Move(tt.pane, tt.dir)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				if !reflect.DeepEqual(got.Rows, Natural().Rows) {
					t.Errorf("a refused move changed the rows to %v", got.Rows)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got.Rows, tt.want) {
				t.Errorf("rows = %v (%v), want %v", got.Rows, err, tt.want)
			}
		})
	}
}

func TestMoveChains(t *testing.T) {
	T, R, S, K := SlotTree, SlotReader, SlotStats, SlotKeys
	type move struct {
		s Slot
		d Dir
	}
	tests := []struct {
		name  string
		moves []move
		want  [][]Slot
	}{
		{"a pane alone in the middle goes to the top", []move{{T, Up}, {S, Up}, {T, Up}}, rowsOf([]Slot{T}, []Slot{S}, []Slot{R}, []Slot{K})},
		{"a pane alone joins the row above", []move{{R, Up}, {K, Left}}, rowsOf([]Slot{R}, []Slot{K, T, S})},
		{"the top row joins the row below", []move{{R, Up}, {R, Left}}, rowsOf([]Slot{R, T, S}, []Slot{K})},
		{"to the right end of the row", []move{{S, Up}, {S, Right}}, rowsOf([]Slot{T, R, S}, []Slot{K})},
		{"up then down comes back to the bottom", []move{{T, Up}, {T, Down}}, rowsOf([]Slot{R, S}, []Slot{K}, []Slot{T})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Natural()
			for _, m := range tt.moves {
				var err error
				if a, err = a.Move(m.s, m.d); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(a.Rows, tt.want) {
				t.Errorf("rows = %v, want %v", a.Rows, tt.want)
			}
		})
	}
}

func TestMoveLeavesTheOriginal(t *testing.T) {
	a := Natural()
	if _, err := a.Move(SlotTree, Down); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a.Rows, Natural().Rows) {
		t.Errorf("rows changed to %v", a.Rows)
	}
}

func TestPaneAloneTakesTheRow(t *testing.T) {
	d := Dims{Tree: 10, Stats: 10, Keys: 3, Rows: 10}
	a, _ := Natural().Move(SlotTree, Up)
	got, err := Compute(Preset{Name: "t"}.Arranged(allShown, true, d, a), 100, 20)
	if err != nil {
		t.Fatal(err)
	}
	want := Layout{
		{SlotTree, Rect{0, 0, 100, 9}},
		{SlotReader, Rect{0, 9, 90, 8}}, {SlotStats, Rect{90, 9, 10, 8}},
		{SlotKeys, Rect{0, 17, 100, 3}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResizedRowsTakeTheirSize(t *testing.T) {
	d := Dims{Tree: 10, Stats: 10, Keys: 3, Rows: 8}
	shared, _ := Natural().ResizeWidth(SlotTree, 4, 10, 40, every)
	alone, _ := Natural().Move(SlotTree, Up)
	alone, _ = alone.ResizeHeight(SlotTree, 4, 8, 8, 20, every)
	tall, _ := Natural().ResizeHeight(SlotStats, 2, 17, 8, 20, every)
	readerRow, _ := Natural().Move(SlotTree, Up)
	readerRow, _ = readerRow.ResizeHeight(SlotReader, -5, 17, 8, 20, every)
	tests := []struct {
		name string
		a    Arrangement
		want Layout
	}{
		{"wider", shared, Layout{{SlotTree, Rect{0, 0, 14, 17}}, {SlotReader, Rect{14, 0, 76, 17}}, {SlotStats, Rect{90, 0, 10, 17}}, {SlotKeys, Rect{0, 17, 100, 3}}}},
		{"alone is taller", alone, Layout{{SlotTree, Rect{0, 0, 100, 12}}, {SlotReader, Rect{0, 12, 90, 5}}, {SlotStats, Rect{90, 12, 10, 5}}, {SlotKeys, Rect{0, 17, 100, 3}}}},
		{"a shared row is taller", tall, Layout{{SlotTree, Rect{0, 0, 10, 19}}, {SlotReader, Rect{10, 0, 80, 19}}, {SlotStats, Rect{90, 0, 10, 19}}, {SlotKeys, Rect{0, 19, 100, 1}}}},
		{"the reader's row is shorter", readerRow, Layout{{SlotTree, Rect{0, 0, 100, 5}}, {SlotReader, Rect{0, 5, 90, 12}}, {SlotStats, Rect{90, 5, 10, 12}}, {SlotKeys, Rect{0, 17, 100, 3}}}},
	}
	for _, tt := range tests {
		got, _ := Compute(Preset{Name: "t"}.Arranged(allShown, true, d, tt.a), 100, 20)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestSqueezed(t *testing.T) {
	min := Rect{W: 20, H: 3}
	ok := Layout{{SlotReader, Rect{0, 0, 30, 5}}, {SlotTree, Rect{30, 0, 10, 5}}}
	for name, tt := range map[string]struct {
		l    Layout
		want bool
	}{
		"fits":              {ok, false},
		"reader too narrow": {Layout{{SlotReader, Rect{0, 0, 19, 5}}}, true},
		"reader too short":  {Layout{{SlotReader, Rect{0, 0, 30, 2}}}, true},
		"pane without room": {Layout{{SlotReader, Rect{0, 0, 30, 5}}, {SlotKeys, Rect{0, 5, 30, 0}}}, true},
		"pane too narrow":   {Layout{{SlotReader, Rect{0, 0, 30, 5}}, {SlotTree, Rect{30, 0, 2, 5}}}, true},
	} {
		if got := Squeezed(tt.l, 3, min); got != tt.want {
			t.Errorf("%s: Squeezed = %v", name, got)
		}
	}
}

// Any run of moves and resizes keeps every pane in one row, leaves no empty
// row, and tiles terminals from 20x8 to 200x60 with the reader on them.
func TestPropRows(t *testing.T) {
	panes := []Slot{SlotReader, SlotTree, SlotStats, SlotKeys}
	rapid.Check(t, func(t *rapid.T) {
		a := Natural()
		for range rapid.IntRange(0, 20).Draw(t, "steps") {
			s := rapid.SampledFrom(panes).Draw(t, "pane")
			if rapid.Bool().Draw(t, "move") {
				a, _ = a.Move(s, rapid.SampledFrom([]Dir{Left, Right, Up, Down}).Draw(t, "edge"))
			} else {
				a = resizeSomehow(t, a, s)
			}
		}
		var flat []Slot
		for _, r := range a.Rows {
			if len(r) == 0 {
				t.Fatalf("empty row in %v", a.Rows)
			}
			flat = append(flat, r...)
		}
		slices.Sort(flat)
		if !slices.Equal(flat, panes) {
			t.Fatalf("panes in rows = %v", a.Rows)
		}
		w, h := rapid.IntRange(20, 200).Draw(t, "w"), rapid.IntRange(8, 60).Draw(t, "h")
		shown := Shown{rapid.Bool().Draw(t, "tree"), rapid.Bool().Draw(t, "stats"), rapid.Bool().Draw(t, "keys")}
		l, err := Compute(Preset{Name: "t"}.Arranged(shown, true, Dims{Tree: 10, Stats: 10, Keys: 3, Rows: 8}, a), w, h)
		if err != nil {
			t.Fatal(err)
		}
		area := 0
		for _, p := range l {
			r := p.Rect
			if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
				t.Fatalf("%v outside %dx%d", p, w, h)
			}
			area += r.W * r.H
		}
		if area != w*h || !slices.ContainsFunc(l, func(p Placement) bool { return p.Slot == SlotReader }) {
			t.Fatalf("area %d of %d, layout %v", area, w*h, l)
		}
	})
}

func TestHiddenPanesDoNotCountAsRowMates(t *testing.T) {
	T, R, S, K := SlotTree, SlotReader, SlotStats, SlotKeys
	onlyKeys := Shown{Keys: true}
	tests := []struct {
		name string
		pane Slot
		dir  Dir
		in   Shown
		want [][]Slot
	}{
		{"alone among hidden mates joins the shown row on the right", R, Right, onlyKeys, rowsOf([]Slot{T, S}, []Slot{K, R})},
		{"alone among hidden mates joins the shown row on the left", R, Left, onlyKeys, rowsOf([]Slot{T, S}, []Slot{R, K})},
		{"the shown end pane is the swap target", T, Right, Shown{Tree: true, Keys: true}, rowsOf([]Slot{R, T, S}, []Slot{K})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Natural().MoveShown(tt.pane, tt.dir, tt.in)
			if err != nil || !reflect.DeepEqual(got.Rows, tt.want) {
				t.Errorf("rows = %v (%v), want %v", got.Rows, err, tt.want)
			}
		})
	}
	if !Natural().AloneShown(R, onlyKeys) || Natural().Alone(R) {
		t.Error("the reader is alone only among hidden mates")
	}
	if _, err := Natural().MoveShown(R, Right, Shown{Tree: true, Keys: true}); err == nil || !strings.Contains(err.Error(), "already at the right edge") {
		t.Errorf("the reader is the last shown pane of its row, err = %v", err)
	}
}

// resizeSomehow resizes the pane s by a drawn amount, in a drawn dimension.
func resizeSomehow(t *rapid.T, a Arrangement, s Slot) Arrangement {
	delta := rapid.IntRange(-30, 30).Draw(t, "delta")
	if rapid.Bool().Draw(t, "wide") {
		a, _ = a.ResizeWidth(s, delta, 10, 40, every)
		return a
	}
	a, _ = a.ResizeHeight(s, delta, 8, 8, 40, every)
	return a
}

func TestLastPaneOfARowWithoutTheReaderTakesTheRest(t *testing.T) {
	T, R, S, K := SlotTree, SlotReader, SlotStats, SlotKeys
	tests := []struct {
		name  string
		rows  [][]Slot
		grow  map[Slot]int
		width map[Slot]int
	}{
		{"tree and stats", rowsOf([]Slot{T, S}, []Slot{R}), map[Slot]int{T: 5}, map[Slot]int{T: 25, S: 75}},
		{"growing the last one has no say", rowsOf([]Slot{T, S}, []Slot{R}), map[Slot]int{S: 30}, map[Slot]int{T: 20, S: 80}},
		{"stats, keys and tree", rowsOf([]Slot{S, K, T}, []Slot{R}), map[Slot]int{S: -2}, map[Slot]int{S: 8, K: 10, T: 82}},
		{"with the reader the last one is fixed too", rowsOf([]Slot{T, R, S}), map[Slot]int{T: 5, S: 5}, map[Slot]int{T: 25, S: 15, R: 60}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Arrangement{Rows: tt.rows, Grow: tt.grow}
			l, err := Compute(Preset{Name: "t"}.Arranged(allShown, true, Dims{Tree: 20, Stats: 10, Keys: 3, Rows: 8}, a), 100, 20)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range l {
				if want, ok := tt.width[p.Slot]; ok && p.Rect.W != want {
					t.Errorf("%s is %d wide, want %d", p.Slot, p.Rect.W, want)
				}
			}
		})
	}
}

func TestPropRowsKeepTilingAfterWidthResizes(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		rows := rapid.SampledFrom([][][]Slot{
			rowsOf([]Slot{SlotTree, SlotStats}, []Slot{SlotReader}, []Slot{SlotKeys}),
			rowsOf([]Slot{SlotStats, SlotKeys, SlotTree}, []Slot{SlotReader}),
			rowsOf([]Slot{SlotTree, SlotReader, SlotStats, SlotKeys}),
		}).Draw(t, "rows")
		a := Arrangement{Rows: rows}
		d := Dims{Tree: 20, Stats: 10, Keys: 3, Rows: 8}
		w := rapid.IntRange(40, 200).Draw(t, "w")
		for range rapid.IntRange(0, 10).Draw(t, "resizes") {
			s := rapid.SampledFrom([]Slot{SlotTree, SlotStats, SlotKeys}).Draw(t, "pane")
			next, err := a.ResizeWidth(s, rapid.IntRange(-300, 300).Draw(t, "delta"), d.Wide(s), w, allShown)
			if err == nil {
				a = next
			}
		}
		l, err := Compute(Preset{Name: "t"}.Arranged(allShown, true, d, a), w, 20)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			sum := 0
			for _, p := range l {
				if slices.Contains(row, p.Slot) {
					sum += p.Rect.W
				}
			}
			if sum != w {
				t.Fatalf("row %v is %d wide on a %d screen: %v", row, sum, w, l)
			}
		}
	})
}
