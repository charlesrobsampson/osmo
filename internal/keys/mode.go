package keys

const Mode Action = "mode" // shows the next read mode: pivot, ticker, scroll

func init() {
	Register(Feature{Name: "mode", Bindings: []Binding{{"r", Mode}}})
}
