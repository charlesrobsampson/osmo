package keys

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// presets are the named keymaps. Each lists only what it changes from home,
// as the keys an action has: the same form a config file's bind uses.
func presets() map[string]map[Action][]string {
	return map[string]map[Action][]string{
		"home": nil,
		"vim": {
			HeadingNext:  {"w"},
			HeadingPrev:  {"b"},
			BlockView:    {"B"},
			SentencePrev: {"h", "("},
			SentenceNext: {"l", ")"},
			Quit:         {"q", "Z Z", "ctrl+c"},
		},
	}
}

// Presets lists the preset names.
func Presets() []string {
	var out []string
	for name := range presets() {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Actions lists every action the reader has a default key for.
func Actions() []Action {
	var out []Action
	for _, f := range features {
		for _, b := range f.Bindings {
			out = append(out, b.Action)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ClashError is the clashes that made a keymap unusable.
type ClashError []Clash

func (e ClashError) Error() string {
	lines := make([]string, len(e))
	for i, c := range e {
		lines[i] = c.String()
	}
	return "key clashes: " + strings.Join(lines, "; ")
}

// Merge is the preset with the config's bind laid over it, clashes included so
// they can be listed. bind gives the keys an action has: it replaces the
// preset's keys for that action, and an empty list unbinds it.
func Merge(preset string, bind map[string][]string) ([]Binding, error) {
	overrides, ok := presets()[preset]
	if !ok {
		return nil, fmt.Errorf("unknown preset %q; the presets are %s", preset, strings.Join(Presets(), ", "))
	}
	bs := Bindings(Home())
	for _, a := range sortedActions(overrides) {
		var err error
		if bs, err = override(bs, a, overrides[a]); err != nil {
			return nil, fmt.Errorf("preset %s: bind %s: %w", preset, a, err)
		}
	}
	userBind := make(map[Action][]string, len(bind))
	for name, seqs := range bind {
		userBind[Action(name)] = seqs
	}
	for _, a := range sortedActions(userBind) {
		var err error
		if bs, err = override(bs, a, userBind[a]); err != nil {
			return nil, fmt.Errorf("bind %s: %w", a, err)
		}
	}
	return bs, nil
}

// FromConfig is the keymap for a config's preset and bind. It refuses one with
// a clash and returns a ClashError naming every pair.
func FromConfig(preset string, bind map[string][]string) (Keymap, error) {
	bs, err := Merge(preset, bind)
	if err != nil {
		return nil, err
	}
	return keymapOf(bs)
}

// Rebind returns km with a on seqs instead of its old keys; no seqs unbinds it.
// It refuses a change that would clash, and km is never changed.
func Rebind(km Keymap, a Action, seqs ...string) (Keymap, error) {
	bs, err := override(Bindings(km), a, seqs)
	if err != nil {
		return nil, fmt.Errorf("rebind %s: %w", a, err)
	}
	return keymapOf(bs)
}

// Overrides is km written the way a config file's bind holds it: the actions
// whose keys differ from the preset's, with their keys. It fails when the
// preset itself cannot be built, so a caller never mistakes that for no changes.
func Overrides(preset string, km Keymap) (map[string][]string, error) {
	base, err := FromConfig(preset, nil)
	if err != nil {
		return nil, fmt.Errorf("overrides of preset %s: %w", preset, err)
	}
	out := map[string][]string{}
	for _, a := range Actions() {
		if have, was := keysOf(km, a), keysOf(base, a); !slices.Equal(have, was) {
			out[string(a)] = have
		}
	}
	return out, nil
}

func keysOf(km Keymap, a Action) []string {
	keys := []string{}
	for seq, act := range km {
		if act == a {
			keys = append(keys, seq)
		}
	}
	slices.Sort(keys)
	return keys
}

func sortedActions(m map[Action][]string) []Action {
	out := make([]Action, 0, len(m))
	for a := range m {
		out = append(out, a)
	}
	slices.Sort(out)
	return out
}

// override puts a on seqs in bs, after checking the action and each key.
func override(bs []Binding, a Action, seqs []string) ([]Binding, error) {
	if !slices.Contains(Actions(), a) {
		return nil, fmt.Errorf("unknown action %q", a)
	}
	out := slices.DeleteFunc(slices.Clone(bs), func(b Binding) bool { return b.Action == a })
	for _, s := range seqs {
		keys := strings.Fields(s)
		if len(keys) == 0 {
			return nil, errors.New("a key cannot be empty (write a space as space)")
		}
		for _, k := range keys {
			if !validKey(k) {
				return nil, fmt.Errorf("%q is not a key osmo reads: write one character, or a name like ctrl+q (lower case), alt+x, space, enter, esc, tab, up, pgdown, f5", k)
			}
		}
		out = append(out, Binding{strings.Join(keys, " "), a})
	}
	return out, nil
}

func keymapOf(bs []Binding) (Keymap, error) {
	if clashes := Check(bs); len(clashes) > 0 {
		return nil, ClashError(clashes)
	}
	km := make(Keymap, len(bs))
	for _, b := range bs {
		km[b.Seq] = b.Action
	}
	return km, nil
}

var keyNames = []string{"space", "enter", "esc", "tab", "backspace", "delete", "insert", "up", "down", "left", "right", "home", "end", "pgup", "pgdown"}

// validKey is whether the reader can produce k: a character, or a key name
// such as space or f5, with optional ctrl+, alt+ and shift+ in front. A letter
// after a modifier is lower case, as the terminal reports it.
func validKey(k string) bool {
	rest := k
	for _, m := range []string{"ctrl+", "alt+", "shift+"} {
		rest = strings.TrimPrefix(rest, m)
	}
	if utf8.RuneCountInString(rest) == 1 {
		r, _ := utf8.DecodeRuneInString(rest)
		return rest == k || !unicode.IsUpper(r)
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(rest, "f")); err == nil && strings.HasPrefix(rest, "f") {
		return n >= 1 && n <= 20
	}
	return slices.Contains(keyNames, rest)
}
