package keys

import "unicode/utf8"

// Action names something the reader can do. Keymaps map keys to actions; the
// reader decides what each action does.
type Action string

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
