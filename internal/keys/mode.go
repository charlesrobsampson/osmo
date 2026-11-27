package keys

const (
	Mode     Action = "mode"      // shows the next read mode: pivot, ticker, scroll, page
	ModeBack Action = "mode_back" // shows the previous read mode, wrapping from pivot to page
)

func init() {
	Register(Feature{Name: "mode", Bindings: []Binding{{"r", Mode}, {"R", ModeBack}}})
}
