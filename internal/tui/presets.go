package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/charlesrobsampson/osmo/internal/keys"
	"github.com/charlesrobsampson/osmo/internal/layout"
)

// slotTabs are the panes of a tabbed slot, in the order the tab key cycles them.
const (
	tabStats = iota
	tabKeys
)

var slotTabs = [...]string{tabStats: "Stats", tabKeys: "Keys"}

func (m Model) preset() layout.Preset { return layout.Presets()[m.presetAt] }

// layoutName is what the screen is called: the saved layout it still is, or
// else the preset.
func (m Model) layoutName() string {
	if name := m.chosenLayout(); name != "" {
		return name
	}
	return m.preset().Name
}

// setPreset makes preset i the screen. The panes start as the preset has them,
// so what the toggles changed is forgotten, and so is how they were moved.
func (m *Model) setPreset(i int) {
	m.presetAt = i
	p := m.preset()
	m.treeOpen, m.treeFocus = p.Shown.Tree, false
	m.treeCur = -2
	m.stats, m.keysOpen, m.slotTab = p.Shown.Stats, p.Shown.Keys, tabStats
	m.arrange, m.paneFocus = layout.Natural(), 0
}

// togglePane shows or hides the stats or the keys pane. In a tabbed preset the
// two share a slot: a pane that is not the visible tab is switched to.
func (m *Model) togglePane(tab int) {
	switch {
	case !m.preset().Tabbed && tab == tabStats:
		m.stats = !m.stats
	case !m.preset().Tabbed:
		m.keysOpen = !m.keysOpen
	case m.stats && m.slotTab == tab:
		m.stats = false
	default:
		m.stats, m.slotTab = true, tab
	}
}

func init() {
	register(feature{name: "presets", actions: map[keys.Action]func(*Model) tea.Cmd{
		keys.PresetNext: func(m *Model) tea.Cmd {
			m.setPreset((m.presetAt + 1) % len(layout.Presets()))
			m.say("layout: " + m.layoutName())
			return nil
		},
		keys.ToggleStats: func(m *Model) tea.Cmd {
			m.togglePane(tabStats)
			return nil
		},
		keys.ToggleKeys: func(m *Model) tea.Cmd {
			m.togglePane(tabKeys)
			return nil
		},
		keys.TabNext: func(m *Model) tea.Cmd {
			if m.preset().Tabbed && m.stats {
				m.slotTab = (m.slotTab + 1) % len(slotTabs)
			}
			return nil
		},
	}})
}
