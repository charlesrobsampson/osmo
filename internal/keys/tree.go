package keys

const (
	Tree Action = "tree"
)

func init() {
	Register(Feature{Name: "tree", Bindings: []Binding{
		{"t", Tree},
	}})
}
