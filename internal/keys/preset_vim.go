package keys

// vim is home with vim's reading keys. :q needs no binding: the command line has it.
func vim() map[Action][]string {
	return map[Action][]string{
		HeadingNext:  {"w"},
		HeadingPrev:  {"b"},
		BlockView:    {"B"},
		SentencePrev: {"h", "("},
		SentenceNext: {"l", ")"},
		Quit:         {"q", "Z Z", "ctrl+c"},
		MarkGo:       {",", "'"},
		JumpBack:     {", ,", "ctrl+o"},
	}
}
