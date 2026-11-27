package tui

import (
	"fmt"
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
	next, err := m.arrange.Move(s, d)
	if err != nil {
		return err.Error()
	}
	m.arrange = next
	return fmt.Sprintf("moved %s %s", s, d)
}

// resizePane is Ctrl-w + -, and :resize. It returns what to tell the reader.
func (m *Model) resizePane(s layout.Slot, delta int) string {
	dims := m.dims()
	base, limit := dims.Tree, m.width-min(readerMinCols, m.width/2)
	switch {
	case s == layout.SlotStats:
		base = dims.Stats
	case s == layout.SlotKeys && m.preset().Tabbed:
		return "keys is a tab of the stats pane in this layout"
	case s == layout.SlotKeys:
		base, limit = dims.Keys, m.paneRows()-readerMinRows
	}
	if s != layout.SlotKeys {
		for _, p := range m.place(true) {
			if p.Slot != s && p.Slot != layout.SlotReader && p.Slot != layout.SlotKeys {
				limit -= p.Rect.W
			}
		}
	}
	// A pane already past the limit, on a small screen, is not shrunk by growing.
	limit = max(limit, m.arrange.Size(s, base))
	next, err := m.arrange.Resize(s, delta, base, limit)
	if err != nil {
		return err.Error()
	}
	m.arrange = next
	return fmt.Sprintf("%s is now %d", s, next.Size(s, base))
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

// movePanes is :move pane edge.
func (m *Model) movePanes(args []string) string {
	if len(args) != 2 {
		return "move which pane where? Try :move tree right"
	}
	s, err := paneNamed(args[0])
	if err != nil {
		return err.Error()
	}
	d, ok := paneDirs[args[1]]
	if !ok {
		return fmt.Sprintf("no edge %q; use left, right, up or down", args[1])
	}
	return m.movePane(s, d)
}

// resizePanes is :resize pane +n or -n; a bare n grows.
func (m *Model) resizePanes(args []string) string {
	if len(args) != 2 {
		return "resize which pane by how much? Try :resize tree +5"
	}
	s, err := paneNamed(args[0])
	if err != nil {
		return err.Error()
	}
	n, err := strconv.Atoi(args[1])
	if err != nil {
		return "give the change as a number of cells, such as +5 or -3"
	}
	return m.resizePane(s, n)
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
	acts[keys.PaneGrow] = func(m *Model) string { return m.resizePane(m.focused(), max(m.matcher.Count(), 1)) }
	acts[keys.PaneShrink] = func(m *Model) string { return m.resizePane(m.focused(), -max(m.matcher.Count(), 1)) }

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
