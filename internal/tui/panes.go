package tui

import (
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
)

const paneNoteExt = "pane-note"

// The least the reader keeps when panes are resized.
const (
	readerMinCols = 20
	readerMinRows = 3
)

var paneDirs = map[string]layout.Dir{
	"left": layout.Left, "right": layout.Right,
	"up": layout.Up, "top": layout.Up,
	"down": layout.Down, "bottom": layout.Down,
}

// Arrangement is how panes have been moved and resized since the preset was
// chosen, for a host that saves the layout.
func (m Model) Arrangement() layout.Arrangement { return m.arrange }

// focused is the pane that has the focus: the tree while it has the keys, else
// the last pane focused, else the reader.
func (m Model) focused() layout.Slot {
	switch {
	case m.treeOpen && m.treeFocus:
		return layout.SlotTree
	case m.paneFocus == 0:
		return layout.SlotReader
	}
	return m.paneFocus
}

func (m *Model) focusPane(d layout.Dir) string {
	from := m.focused()
	to := layout.Focus(m.place(m.paused()), from, d)
	if to == from {
		return fmt.Sprintf("no pane %s of %s", d, from)
	}
	m.endHold()
	m.paneFocus, m.treeFocus = to, to == layout.SlotTree
	m.treeOpen = m.treeOpen || m.treeFocus
	return "focus: " + to.String()
}

// movePane is Ctrl-w H J K L and :move. It returns what to tell the reader.
func (m *Model) movePane(s layout.Slot, d layout.Dir) string {
	if s == layout.SlotKeys && m.preset().Tabbed {
		return "keys is a tab of the stats pane in this layout"
	}
	next, err := m.arrange.MoveShown(s, d, m.paneShown(m.treeWanted()))
	if err != nil {
		return err.Error()
	}
	m.arrange = next
	return fmt.Sprintf("moved %s %s", s, d)
}

// resizePane is Ctrl-w + - > < and :resize. It returns what to tell the reader.
// A pane has a width only in a row it shares; its height is the height of its row.
func (m *Model) resizePane(s layout.Slot, delta int, wide bool) string {
	if s == layout.SlotKeys && m.preset().Tabbed {
		return "keys is a tab of the stats pane in this layout"
	}
	dims, placed := m.dims(), m.place(true)
	shown := m.paneShown(m.treeWanted())
	rects := map[layout.Slot]layout.Rect{}
	for _, p := range placed {
		rects[p.Slot] = p.Rect
	}
	current := rects[s]
	if wide {
		var row []layout.Slot
		for _, p := range placed {
			if sameRow(m.arrange, s, p.Slot) {
				row = append(row, p.Slot)
			}
		}
		takesRest := len(row) > 1 && !slices.Contains(row, layout.SlotReader)
		// The last pane of a row without the reader takes what the others
		// leave, so the pane before it is the one to change, as in vim.
		pane := s
		if takesRest && s == row[len(row)-1] {
			pane, delta = row[len(row)-2], -delta
		}
		delta = max(delta, min(paneMinCols-rects[pane].W, 0))
		// The reader keeps what it needs, and so do the other panes in the way.
		limit := m.width
		for _, other := range row {
			switch {
			case other == pane:
			case other == layout.SlotReader:
				limit -= min(readerMinCols, m.width/2)
			case takesRest && other == row[len(row)-1]:
				limit -= paneMinCols
			default:
				limit -= rects[other].W
			}
		}
		// A pane already past the limit, on a small screen, is not shrunk by growing.
		base := dims.Wide(pane)
		limit = max(limit, m.arrange.SizeShown(pane, base, shown))
		next, err := m.arrange.ResizeWidth(pane, delta, base, limit, shown)
		if err != nil {
			return err.Error()
		}
		was := m.arrange
		m.arrange = next
		drawn := current.W
		for _, p := range m.place(true) {
			if p.Slot == s {
				drawn = p.Rect.W
			}
		}
		if drawn == current.W {
			m.arrange = was
			return fmt.Sprintf("%s stays %d wide: no room to change it", s, drawn)
		}
		return fmt.Sprintf("%s is now %d wide", s, drawn)
	}
	// The other rows keep their height if they have one, else a row (the
	// reader's row what the reader needs), and so do the rules between them.
	limit := m.paneRows()
	for _, p := range placed {
		if p.Slot == layout.SlotRule {
			limit -= p.Rect.H
		}
	}
	for _, row := range m.arrange.Rows {
		first := slices.IndexFunc(placed, func(p layout.Placement) bool { return slices.Contains(row, p.Slot) })
		switch {
		case first < 0 || slices.Contains(row, s):
		case m.arrange.RowHeight(placed[first].Slot, dims, shown) > 0:
			limit -= m.arrange.RowHeight(placed[first].Slot, dims, shown)
		case slices.Contains(row, layout.SlotReader):
			limit -= readerMinRows
		default:
			limit--
		}
	}
	if sameRow(m.arrange, s, layout.SlotReader) {
		delta = max(delta, readerMinRows-current.H)
	}
	base := dims.Tall(s)
	limit = max(limit, current.H)
	if current.H == 0 {
		current.H = m.arrange.SizeShown(s, base, shown)
	}
	next, err := m.arrange.ResizeHeight(s, delta, current.H, base, limit, shown)
	if err != nil {
		return err.Error()
	}
	// The screen can hide rows for lack of room, so the height told is the one drawn.
	was := m.arrange
	m.arrange = next
	for _, p := range m.place(true) {
		if p.Slot == s && p.Rect.H == current.H {
			m.arrange = was
			return fmt.Sprintf("%s row stays %d tall: no room to change it", s, current.H)
		} else if p.Slot == s {
			return fmt.Sprintf("%s row is now %d tall", s, p.Rect.H)
		}
	}
	return fmt.Sprintf("%s row is now %d tall", s, current.H+delta)
}

// sameRow says whether the panes a and b are in one row of a.
func sameRow(a layout.Arrangement, x, y layout.Slot) bool {
	for _, row := range a.Rows {
		if slices.Contains(row, x) {
			return slices.Contains(row, y)
		}
	}
	return false
}

// firstOfRow says whether s is the first of its row among the placed panes, so
// that a row's height is counted once.
func firstOfRow(a layout.Arrangement, placed layout.Layout, s layout.Slot) bool {
	for _, p := range placed {
		if sameRow(a, s, p.Slot) {
			return p.Slot == s
		}
	}
	return false
}

// paneNamed finds the pane a command names.
func paneNamed(name string) (layout.Slot, error) {
	for s := layout.SlotReader; s <= layout.SlotKeys; s++ {
		if s.String() == name {
			return s, nil
		}
	}
	return 0, fmt.Errorf("no pane %q; the panes are reader, tree, stats and keys", name)
}

// movePanes is :move pane edge, or :move pane row top|bottom to say that the
// pane gets a row of its own.
func (m *Model) movePanes(args []string) string {
	if len(args) == 3 && args[1] == "row" {
		if d := paneDirs[args[2]]; d != layout.Up && d != layout.Down {
			return fmt.Sprintf("no place %q for a row; use top or bottom", args[2])
		}
		args = []string{args[0], args[2]}
	}
	if len(args) != 2 {
		return "move which pane where? Try :move tree right or :move tree row top"
	}
	s, err := paneNamed(args[0])
	if err != nil {
		return err.Error()
	}
	d, ok := paneDirs[args[1]]
	if !ok {
		return fmt.Sprintf("no edge %q; use left, right, up, down, top or bottom", args[1])
	}
	return m.movePane(s, d)
}

// resizePanes is :resize pane [height|width] +n or -n; a number alone is the
// height, as for ctrl+w + and -, and a bare n grows.
func (m *Model) resizePanes(args []string) string {
	if len(args) < 2 || len(args) > 3 {
		return "resize which pane by how much? Try :resize tree +5 or :resize tree width +5"
	}
	s, err := paneNamed(args[0])
	if err != nil {
		return err.Error()
	}
	wide := false
	if len(args) == 3 {
		switch args[1] {
		case "height":
		case "width":
			wide = true
		default:
			return fmt.Sprintf("no dimension %q; use height or width", args[1])
		}
	}
	n, err := strconv.Atoi(args[len(args)-1])
	if err != nil {
		return "give the change as a number of cells, such as +5 or -3"
	}
	return m.resizePane(s, n, wide)
}

// barRight says whether the bar of a pane drawn left of the reader is on its
// right, the side that faces the reader.
func (m Model) barRight(s layout.Slot) bool {
	var at, reader int
	for _, p := range m.place(m.paused()) {
		switch p.Slot {
		case s:
			at = p.Rect.X
		case layout.SlotReader:
			reader = p.Rect.X
		}
	}
	return at < reader
}

func init() {
	acts := map[keys.Action]func(*Model) string{}
	for a, d := range map[keys.Action]layout.Dir{
		keys.PaneFocusLeft: layout.Left, keys.PaneFocusRight: layout.Right,
		keys.PaneFocusUp: layout.Up, keys.PaneFocusDown: layout.Down,
	} {
		acts[a] = func(m *Model) string { return m.focusPane(d) }
	}
	for a, d := range map[keys.Action]layout.Dir{
		keys.PaneMoveLeft: layout.Left, keys.PaneMoveRight: layout.Right,
		keys.PaneMoveUp: layout.Up, keys.PaneMoveDown: layout.Down,
	} {
		acts[a] = func(m *Model) string { return m.movePane(m.focused(), d) }
	}
	for a, resize := range map[keys.Action]struct {
		sign int
		wide bool
	}{
		keys.PaneGrow: {1, false}, keys.PaneShrink: {-1, false},
		keys.PaneWider: {1, true}, keys.PaneNarrower: {-1, true},
	} {
		acts[a] = func(m *Model) string {
			return m.resizePane(m.focused(), resize.sign*max(m.matcher.Count(), 1), resize.wide)
		}
	}

	handlers := map[keys.Action]func(*Model) tea.Cmd{}
	for a, do := range acts {
		handlers[a] = func(m *Model) tea.Cmd {
			setExt(m, paneNoteExt, do(m))
			return nil
		}
	}
	register(feature{name: "panes", actions: handlers,
		key: func(m Model, _ tea.KeyPressMsg) (Model, tea.Cmd, bool) {
			if ext[string](m, paneNoteExt) != "" {
				setExt(&m, paneNoteExt, "")
			}
			return m, nil, false
		},
		status: func(m Model) (string, string) {
			return "", cond.Truncate(ext[string](m, paneNoteExt), m.width, ellipsis)
		}})
}
