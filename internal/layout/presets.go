package layout

import "slices"

// Shown says which of the optional panes a screen shows. The reader is always
// shown.
type Shown struct{ Tree, Stats, Keys bool }

// Dims are the sizes of the optional panes: the width of the tree and stats
// columns and the height of the keys row, in cells.
type Dims struct{ Tree, Stats, Keys int }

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

// Tree is the layout of the preset with the panes of s: the tree on the left
// and the stats on the right of the reader, and the keys under all three.
// Panes the preset reveals are hidden until paused.
func (p Preset) Tree(s Shown, paused bool, d Dims) Tree {
	hide := p.Reveal && !paused
	row := Node{Axis: Row}
	if s.Tree {
		row.Children = append(row.Children, Node{Slot: SlotTree, Size: Size{Fixed: d.Tree}, Hidden: hide})
	}
	row.Children = append(row.Children, Node{Slot: SlotReader})
	if s.Stats {
		row.Children = append(row.Children, Node{Slot: SlotStats, Size: Size{Fixed: d.Stats}, Hidden: hide})
	}
	root := row
	if s.Keys && !p.Tabbed {
		root = Node{Axis: Column, Children: []Node{row,
			{Slot: SlotKeys, Size: Size{Fixed: d.Keys}, Hidden: hide}}}
	}
	return Tree{Root: root, Reserve: p.Reveal}
}
