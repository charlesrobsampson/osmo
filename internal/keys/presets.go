package keys

const (
	PresetNext  Action = "preset_next"  // the next layout preset, wrapping, with its own panes
	ToggleStats Action = "toggle_stats" // shows or hides the stats pane
	ToggleKeys  Action = "toggle_keys"  // shows or hides the keys pane
	Help        Action = "help"         // opens the full help over everything
	TabNext     Action = "tab_next"     // the next tab of the slot that holds tabs
)

func init() {
	Register(Feature{Name: "presets", Bindings: []Binding{
		{"tab", PresetNext},
		{"i", ToggleStats},
		{"K", ToggleKeys},
		{"?", Help},
		{"T", TabNext},
	}})
}
