package keys

const (
	LongCycle   Action = "long_cycle"   // shows long tokens as the next of: ticker, split, whole
	WindowLeft  Action = "window_left"  // moves the window on a whole long token back
	WindowRight Action = "window_right" // moves the window on a whole long token on
)

func init() {
	Register(Feature{Name: "long", Bindings: []Binding{
		{"L", LongCycle},
		{"<", WindowLeft},
		{">", WindowRight},
	}})
}
