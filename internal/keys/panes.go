package keys

const (
	PaneFocusLeft  Action = "pane_focus_left"  // focus the pane left of the focused one
	PaneFocusDown  Action = "pane_focus_down"  // focus the pane below
	PaneFocusUp    Action = "pane_focus_up"    // focus the pane above
	PaneFocusRight Action = "pane_focus_right" // focus the pane right of it
	PaneMoveLeft   Action = "pane_move_left"   // move the focused pane to the left edge
	PaneMoveDown   Action = "pane_move_down"   // move the focused pane below
	PaneMoveUp     Action = "pane_move_up"     // move the focused pane above
	PaneMoveRight  Action = "pane_move_right"  // move the focused pane to the right edge
	PaneGrow       Action = "pane_grow"        // make the focused pane's row taller
	PaneShrink     Action = "pane_shrink"      // make the focused pane's row shorter
	PaneWider      Action = "pane_wider"       // make the focused pane wider
	PaneNarrower   Action = "pane_narrower"    // make the focused pane narrower
)

func init() {
	Register(Feature{Name: "panes", Bindings: []Binding{
		{"ctrl+w h", PaneFocusLeft},
		{"ctrl+w j", PaneFocusDown},
		{"ctrl+w k", PaneFocusUp},
		{"ctrl+w l", PaneFocusRight},
		{"ctrl+w H", PaneMoveLeft},
		{"ctrl+w J", PaneMoveDown},
		{"ctrl+w K", PaneMoveUp},
		{"ctrl+w L", PaneMoveRight},
		{"ctrl+w +", PaneGrow},
		{"ctrl+w -", PaneShrink},
		{"ctrl+w >", PaneWider},
		{"ctrl+w <", PaneNarrower},
	}})
}
