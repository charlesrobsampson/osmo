package keys

// BlockView opens the block the reader is on, whole and full screen.
const BlockView Action = "block_view"

func init() {
	Register(Feature{Name: "view", Bindings: []Binding{{"b", BlockView}}})
}
