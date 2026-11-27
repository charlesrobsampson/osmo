package layout

import "slices"

// Shown says which of the optional panes a screen shows. The reader is always
// shown.
type Shown struct{ Tree, Stats, Keys bool }

// Dims are the sizes of the optional panes in cells: the width of the tree and
// stats, the height of the keys row, and the height a pane other than the keys
// has when it is alone in its row and has been resized. The keys are as wide as
// the stats when they share a row. Rule is the height of the line between
// stacked rows, 0 for no lines.
type Dims struct{ Tree, Stats, Keys, Rows, Rule int }

// Wide is the width the preset gives the pane s in a row it shares.
func (d Dims) Wide(s Slot) int {
	switch s {
	case SlotTree:
		return d.Tree
	case SlotStats, SlotKeys:
		return d.Stats
	}
	return 0
}

// Tall is the height the preset gives the pane s in a row of its own.
func (d Dims) Tall(s Slot) int {
	if s == SlotKeys {
		return d.Keys
	}
	return d.Rows
}

// Preset is a named arrangement of panes. The table in Presets is the one
// place that says what each preset holds.
type Preset struct {
	Name string

	// Shown is what the preset starts with; toggles change it from there.
	Shown Shown

	// Reveal keeps the shown panes blank, in their reserved space, while the
	// text flows, and fills them on pause. The reader cannot move.
	Reveal bool

	// Tabbed puts the stats and keys panes in one slot, the stats slot, to
	// be cycled; Shown.Keys is not used then.
	Tabbed bool

	// QuietStatus leaves the status row blank unless a message or a prompt
	// has something to say. The row is kept, so the reader does not move.
	QuietStatus bool

	// QuietTitle does the same for the title row at the top.
	QuietTitle bool
}

// DefaultPreset is the one a reader starts with.
const DefaultPreset = "quiet"

// Presets lists the presets in the order Tab cycles them.
func Presets() []Preset {
	return []Preset{
		{Name: "bare", QuietStatus: true, QuietTitle: true},
		{Name: DefaultPreset},
		{Name: "guided", Shown: Shown{Keys: true}},
		{Name: "dash", Shown: Shown{Stats: true}, Tabbed: true},
		{Name: "cockpit", Shown: Shown{Tree: true, Stats: true, Keys: true}},
		{Name: "pop", Shown: Shown{Tree: true, Stats: true, Keys: true}, Reveal: true},
	}
}

// PresetIndex is the place of the preset called name in Presets, or -1.
func PresetIndex(name string) int {
	return slices.IndexFunc(Presets(), func(p Preset) bool { return p.Name == name })
}

// Tree is the layout of the preset with the panes of s as the preset places
// them: the tree on the left and the stats on the right of the reader, and the
// keys under all three. Panes the preset reveals are hidden until paused.
func (p Preset) Tree(s Shown, paused bool, d Dims) Tree {
	return p.Arranged(s, paused, d, Natural())
}

// Arranged is Tree with the panes moved and resized as a says. Rows with no
// shown pane take no space.
func (p Preset) Arranged(s Shown, paused bool, d Dims, a Arrangement) Tree {
	hide := p.Reveal && !paused
	shown := map[Slot]bool{SlotReader: true, SlotTree: s.Tree, SlotStats: s.Stats, SlotKeys: s.Keys && !p.Tabbed}
	root := Node{Axis: Column}
	for _, slots := range a.Rows {
		var present []Slot
		for _, slot := range slots {
			if shown[slot] {
				present = append(present, slot)
			}
		}
		if len(present) == 0 {
			continue
		}
		if d.Rule > 0 && len(root.Children) > 0 {
			root.Children = append(root.Children, Node{Slot: SlotRule, Hidden: hide, Size: Size{Fixed: d.Rule}})
		}
		alone := len(present) == 1
		row := Node{Axis: Row}
		for _, slot := range present {
			pane := Node{Slot: slot, Hidden: hide && slot != SlotReader}
			if slot != SlotReader && !alone {
				pane.Size.Fixed = a.size(slot, d.Wide(slot), false)
			}
			row.Children = append(row.Children, pane)
		}
		switch only := present[0]; {
		case !alone || only == SlotReader:
		case only == SlotKeys:
			row.Size.Fixed = a.size(only, d.Keys, true)
		case a.Tall[only] != 0:
			row.Size.Fixed = a.size(only, d.Tall(only), true)
		}
		root.Children = append(root.Children, row)
	}
	return Tree{Root: root, Reserve: p.Reveal}
}

// Squeezed says whether the layout leaves a pane without room: a shown pane
// narrower than minPane cells or without a row, or a reader smaller than min.
// A rule squeezed to nothing is only a line not drawn.
// The panes of such a layout are not worth drawing.
func Squeezed(l Layout, minPane int, min Rect) bool {
	for _, p := range l {
		r := p.Rect
		if p.Slot == SlotRule {
			continue
		}
		if r.W < minPane || r.H < 1 || p.Slot == SlotReader && (r.W < min.W || r.H < min.H) {
			return true
		}
	}
	return false
}
