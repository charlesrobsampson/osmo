package layout

import (
	"slices"
	"testing"
)

func rulesAt(l Layout) []int {
	var ys []int
	for _, p := range l {
		if p.Slot == SlotRule && p.Rect.H > 0 {
			ys = append(ys, p.Rect.Y)
		}
	}
	return ys
}

func TestRulesSitBetweenStackedRows(t *testing.T) {
	T, R, S, K := SlotTree, SlotReader, SlotStats, SlotKeys
	dims := Dims{Tree: 12, Stats: 10, Keys: 2, Rows: 4, Rule: 1}
	cockpit := Preset{Shown: Shown{Tree: true, Stats: true, Keys: true}}
	tests := []struct {
		name   string
		preset Preset
		shown  Shown
		rows   [][]Slot
		dims   Dims
		h      int
		want   []int
	}{
		{"reader alone", Preset{}, Shown{}, Natural().Rows, dims, 20, nil},
		{"two rows", cockpit, allShown, Natural().Rows, dims, 20, []int{17}},
		{"keys hidden", cockpit, Shown{Tree: true, Stats: true}, Natural().Rows, dims, 20, nil},
		{"three rows", cockpit, allShown, rowsOf([]Slot{T}, []Slot{R, S}, []Slot{K}), dims, 20, []int{8, 17}},
		{"shared row between", cockpit, allShown, rowsOf([]Slot{R}, []Slot{T, S}, []Slot{K}), dims, 20, []int{8, 17}},
		{"row of hidden panes", cockpit, Shown{Keys: true}, rowsOf([]Slot{R}, []Slot{T, S}, []Slot{K}), dims, 20, []int{17}},
		{"no rule height", cockpit, allShown, Natural().Rows, Dims{Tree: 12, Stats: 10, Keys: 2}, 20, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := Arrangement{Rows: tt.rows}
			l, err := Compute(tt.preset.Arranged(tt.shown, true, tt.dims, a), 40, tt.h)
			if err != nil {
				t.Fatal(err)
			}
			if got := rulesAt(l); !slices.Equal(got, tt.want) {
				t.Errorf("rules at rows %v, want %v\n%v", got, tt.want, l)
			}
			total := 0
			for _, p := range l {
				if p.Rect.X == 0 {
					total += p.Rect.H
				}
			}
			if total != tt.h {
				t.Errorf("the left column is %d rows, want %d", total, tt.h)
			}
		})
	}
}

func TestRulesAreRevealedWithTheirPanes(t *testing.T) {
	dims := Dims{Tree: 12, Stats: 10, Keys: 2, Rows: 4, Rule: 1}
	pop := Preset{Shown: allShown, Reveal: true}
	flowing, err := Compute(pop.Arranged(allShown, false, dims, Natural()), 40, 20)
	if err != nil {
		t.Fatal(err)
	}
	paused, _ := Compute(pop.Arranged(allShown, true, dims, Natural()), 40, 20)
	if len(rulesAt(flowing)) != 0 || !slices.Equal(rulesAt(paused), []int{17}) {
		t.Errorf("rules flowing %v, paused %v; want none, then one at row 17", rulesAt(flowing), rulesAt(paused))
	}
	reader := func(l Layout) Rect {
		return l[slices.IndexFunc(l, func(p Placement) bool { return p.Slot == SlotReader })].Rect
	}
	if reader(flowing) != reader(paused) {
		t.Errorf("the reader moved from %v to %v when the panes were revealed", reader(flowing), reader(paused))
	}
}

func TestFocusSkipsRules(t *testing.T) {
	dims := Dims{Tree: 12, Stats: 10, Keys: 2, Rule: 1}
	cockpit := Preset{Shown: allShown}
	l, _ := Compute(cockpit.Arranged(allShown, true, dims, Natural()), 40, 20)
	if got := Focus(l, SlotReader, Down); got != SlotKeys {
		t.Errorf("down from the reader = %s, want keys", got)
	}
	if got := Focus(l, SlotKeys, Up); got != SlotTree && got != SlotReader && got != SlotStats {
		t.Errorf("up from the keys = %s, want a pane", got)
	}
}

func TestSqueezedIgnoresEmptyRules(t *testing.T) {
	l := Layout{{SlotReader, Rect{0, 0, 40, 5}}, {SlotRule, Rect{0, 5, 40, 0}}, {SlotKeys, Rect{0, 5, 40, 2}}}
	if Squeezed(l, 3, Rect{W: 20, H: 3}) {
		t.Error("an empty rule squeezes the layout")
	}
}
