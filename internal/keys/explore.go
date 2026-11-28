package keys

const Explore Action = "explore" // leaves the document for the file explorer, on its folder

func init() {
	Register(Feature{Name: "explore", Bindings: []Binding{{"E", Explore}}})
}
