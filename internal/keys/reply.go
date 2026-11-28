package keys

// Reply opens the editor on the turn the reader is in and appends what is written
// to the followed conversation file. It is not r, which is mode.
const Reply Action = "reply"

func init() {
	Register(Feature{Name: "reply", Bindings: []Binding{{"a", Reply}}})
}
