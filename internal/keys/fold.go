package keys

// The fold actions act on a section of the tree. They fold the tree only: the
// reader reads a collapsed section like any other.
const (
	FoldToggle   Action = "fold_toggle"
	FoldClose    Action = "fold_close"
	FoldOpen     Action = "fold_open"
	FoldOpenAll  Action = "fold_open_all"
	FoldCloseAll Action = "fold_close_all"
)

func init() {
	Register(Feature{Name: "fold", Bindings: []Binding{
		{"z a", FoldToggle},
		{"z c", FoldClose},
		{"z o", FoldOpen},
		{"z R", FoldOpenAll},
		{"z M", FoldCloseAll},
	}})
}
