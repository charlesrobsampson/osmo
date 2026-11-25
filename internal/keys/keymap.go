package keys

import "unicode/utf8"

// Action names something the reader can do. Keymaps map keys to actions; the
// reader decides what each action does.
type Action string

const (
	PlayPause    Action = "play_pause"
	HoldForward  Action = "hold_forward"
	HoldBack     Action = "hold_back"
	SentencePrev Action = "sentence_prev"
	SentenceNext Action = "sentence_next"
	Slower       Action = "slower"
	Faster       Action = "faster"
	Quit         Action = "quit"
	Top          Action = "top"
	Bottom       Action = "bottom"
	Tree         Action = "tree"
	Peek         Action = "peek"       // opens peek, and while open shows the next level
	PeekClose    Action = "peek_close" // closes peek

	HeadingPrev Action = "heading_prev"
	HeadingNext Action = "heading_next"
	Percent     Action = "percent" // jumps to the typed count as a percent of the document

	Search     Action = "search"
	SearchNext Action = "search_next"
	SearchPrev Action = "search_prev"
)

// Keymap maps a key sequence to an action. A sequence is one or more keys
// written as Bubble Tea names them ("j", "G", "space", "ctrl+c"), separated by
// a space: "g g" is two presses of g.
type Keymap map[string]Action

// KeyFor returns the single-character key bound to a, for actions that need to
// know their key (the hold keys). Named keys such as "space" do not count.
func (k Keymap) KeyFor(a Action) (rune, bool) {
	var found rune
	for seq, act := range k {
		if act != a {
			continue
		}
		r, n := utf8.DecodeRuneInString(seq)
		if n != len(seq) || r == utf8.RuneError {
			continue
		}
		if found == 0 || r < found { // deterministic when bound twice
			found = r
		}
	}
	return found, found != 0
}

// Home is the home preset.
func Home() Keymap {
	return Keymap{
		"space":  PlayPause,
		"j":      HoldForward,
		"k":      HoldBack,
		"h":      SentencePrev,
		"l":      SentenceNext,
		"s":      Slower,
		"f":      Faster,
		"q":      Quit,
		"ctrl+c": Quit,
		"g g":    Top,
		"G":      Bottom,
		"t":      Tree,
		"d":      Peek,
		"D":      PeekClose,
		"w":      HeadingPrev,
		"e":      HeadingNext,
		"%":      Percent,
		"/":      Search,
		"n":      SearchNext,
		"N":      SearchPrev,
	}
}
