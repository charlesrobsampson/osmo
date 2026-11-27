package keys

const (
	MarkSet     Action = "mark_set"     // the next key names a mark to set
	MarkGo      Action = "mark_go"      // the next key names a mark to jump to
	JumpBack    Action = "jump_back"    // follows MarkGo's key: back along the jump trail
	JumpForward Action = "jump_forward" // follows MarkGo's key: forward along the jump trail
	Marks       Action = "marks"        // opens the marks and jump trail list
)

// MarkGo is a binding by itself, so JumpBack and JumpForward are not matched
// as longer sequences: the reader reads the key after MarkGo and looks them up
// as the MarkGo key and that key, which keeps them rebindable.
func init() {
	Register(Feature{Name: "marks", Bindings: []Binding{
		{"m", MarkSet},
		{",", MarkGo},
		{", ,", JumpBack},
		{", .", JumpForward},
		{"M", Marks},
	}, Chords: []Chord{{JumpBack, MarkGo}, {JumpForward, MarkGo}}})
}
