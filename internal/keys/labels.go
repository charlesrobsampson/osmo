package keys

// LabelRight says the ? mark on the turn the reader is in was right, LabelWrong
// that it was wrong. They do nothing outside follow mode.
const (
	LabelRight Action = "label_right"
	LabelWrong Action = "label_wrong"
)

func init() {
	Register(Feature{Name: "labels", Bindings: []Binding{
		{"c", LabelRight},
		{"x", LabelWrong},
	}})
}
