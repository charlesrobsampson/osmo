package tui

import (
	"slices"
	"sort"

	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// feature is what one feature of the reader contributes to the model. Each
// feature registers itself from its own file; every field is optional, and the
// shared code only walks the registered features, by name.
type feature struct {
	name string

	// actions are what the feature's key bindings do (see internal/keys).
	actions map[keys.Action]func(*Model) tea.Cmd

	// key sees a key before the keymap does, and says whether it took it. The
	// model it returns is kept even when it did not take the key.
	key func(Model, tea.KeyPressMsg) (Model, tea.Cmd, bool)

	// modal says the feature has the keyboard: key release is not read as a hold.
	modal func(Model) bool

	// side draws a column of the given width beside the reader, or the whole
	// screen when the width is the screen's. ok is false when there is none.
	side func(m Model, rows int) (lines []string, cols int, ok bool)

	// body draws the reader's own area instead of the word.
	body func(m Model, rows, width int) ([]string, bool)

	// status changes the status row: line replaces all of it, heading only
	// replaces the section title. Both empty leaves it alone.
	status func(Model) (heading, line string)

	// sync runs after every message, to keep the feature's state in step.
	sync func(Model) Model
}

var features []feature

func register(f feature) {
	features = append(features, f)
	sort.SliceStable(features, func(i, j int) bool { return features[i].name < features[j].name })
}

// action finds the handler for a bound action.
func action(a keys.Action) (func(*Model) tea.Cmd, bool) {
	for _, f := range features {
		if h, ok := f.actions[a]; ok {
			return h, true
		}
	}
	return nil, false
}

func (m Model) modal() bool {
	return slices.ContainsFunc(features, func(f feature) bool { return f.modal != nil && f.modal(m) })
}

// ext is a feature's own state, for features that do not add a field to Model.
func ext[T any](m Model, name string) T {
	v, _ := m.ext[name].(T)
	return v
}

// setExt stores a feature's state. The map is copied, so earlier copies of the
// model keep what they had.
func setExt(m *Model, name string, v any) {
	next := make(map[string]any, len(m.ext)+1)
	for k, old := range m.ext {
		next[k] = old
	}
	next[name] = v
	m.ext = next
}
