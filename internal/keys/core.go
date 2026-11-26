package keys

const (
	PlayPause    Action = "play_pause"
	SentencePrev Action = "sentence_prev"
	SentenceNext Action = "sentence_next"
	Slower       Action = "slower"
	Faster       Action = "faster"
	Quit         Action = "quit"
)

func init() {
	Register(Feature{Name: "core", Bindings: []Binding{
		{"space", PlayPause},
		{"h", SentencePrev},
		{"l", SentenceNext},
		{"s", Slower},
		{"f", Faster},
		{"q", Quit},
		{"ctrl+c", Quit},
	}})
}
