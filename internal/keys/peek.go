package keys

const (
	Peek      Action = "peek"       // opens peek, and while open shows the next level
	PeekClose Action = "peek_close" // closes peek
)

func init() {
	Register(Feature{Name: "peek", Bindings: []Binding{
		{"d", Peek},
		{"D", PeekClose},
	}})
}
