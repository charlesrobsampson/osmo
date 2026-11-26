package keys

const Mode Action = "mode" // shows the next read mode: pivot, ticker, scroll, page

func init() {
	Register(Feature{Name: "mode", Bindings: []Binding{{"r", Mode}}})
}
