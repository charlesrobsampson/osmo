package tui

import (
	"strconv"

	tea "charm.land/bubbletea/v2"
)

func init() {
	register(feature{name: "count",
		status: func(m Model) (string, string) {
			if n := m.matcher.Typed(); n > 0 {
				return "", "count " + strconv.Itoa(n)
			}
			return "", ""
		}})
}

// dropCount clears a count typed and not yet used. Esc does only that, so it
// does not also close the tree, peek or a block.
func (m Model) dropCount(msg tea.KeyPressMsg) (Model, bool) {
	if keyName(msg) != "esc" || m.matcher.Typed() == 0 {
		return m, false
	}
	m.matcher.Reset()
	return m, true
}
