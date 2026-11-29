package keys

// ContextKey is a key that does something only while one view has the
// keyboard. Its keys are those the keymap has for Action, if any, and Fixed,
// the keys the view reads whatever the keymap says.
type ContextKey struct {
	View   string
	Action Action
	Fixed  []string
	Text   string
}

// Contexts lists what the keys do inside peek, the tree, a kept search and the
// help, in the order the full help shows them.
func Contexts() []ContextKey {
	return []ContextKey{
		{"counts", "", []string{"1-9"}, "before w e h l n N, or j k in the tree and peek, repeat it: 12w; esc clears"},
		{"peek", Peek, nil, "next level"},
		{"peek", HoldForward, nil, "scroll down"},
		{"peek", HoldBack, nil, "scroll up"},
		{"peek", SentenceNext, nil, "next sentence"},
		{"peek", SentencePrev, nil, "previous sentence"},
		{"peek", "", []string{"y"}, "copy what is shown"},
		{"peek", PeekClose, []string{"esc"}, "close"},
		{"peek", PlayPause, nil, "close"},
		{"block", BlockView, nil, "open the block shown whole (pivot and ticker: its placeholder; page and scroll: the one the reader stopped at or that does not fit)"},
		{"block", "", []string{"enter"}, "the same as the block key on a placeholder, or on a block the reader stopped at"},
		{"block", "", []string{"space"}, "page and scroll: carry on past the block the reader stopped at"},
		{"open block", "", []string{"space"}, "carry on after it"},
		{"open block", "", []string{"enter"}, "close it and rest on the next word, paused"},
		{"open block", HoldForward, nil, "scroll down"},
		{"open block", HoldBack, nil, "scroll up"},
		{"open block", SentenceNext, nil, "scroll a table or code right"},
		{"open block", SentencePrev, nil, "scroll a table or code left"},
		{"open block", "", []string{"esc"}, "close it and go back to where reading was"},
		{"tree", "", []string{"j", "down"}, "next item"},
		{"tree", "", []string{"k", "up"}, "previous item"},
		{"tree", "", []string{"enter"}, "go to the item"},
		{"tree", "", []string{"-"}, "fold or unfold the section (the fold keys z a, z c, z o work too)"},
		{"tree", Tree, nil, "move the keys between the tree and the reader"},
		{"tree", TreeClose, []string{"esc"}, "close (esc only while the tree has the keys)"},
		{"explorer from the reader", "", []string{"esc", "q", "ctrl+c"}, "back to the document"},
		{"search results", "", []string{"esc"}, "back to where you were"},
		{"search results", "", []string{"t"}, "keep the new place"},
		{"help", HoldForward, []string{"down"}, "scroll down"},
		{"help", HoldBack, []string{"up"}, "scroll up"},
		{"help", "", []string{"pgdown"}, "page down"},
		{"help", "", []string{"pgup"}, "page up"},
		{"help", "", []string{"home"}, "top"},
		{"help", "", []string{"end"}, "bottom"},
		{"help", Help, []string{"esc"}, "close"},
	}
}
