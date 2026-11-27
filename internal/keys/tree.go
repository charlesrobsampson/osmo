package keys

const (
	Tree      Action = "tree"       // opens the tree with the keys, or moves the keys between the tree and the reader
	TreeClose Action = "tree_close" // closes the tree whoever has the keys
)

func init() {
	Register(Feature{Name: "tree", Bindings: []Binding{
		{"t", Tree},
		{"o", TreeClose},
	}})
}
