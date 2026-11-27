package keys

import (
	"slices"
	"sort"
)

// Binding is a default key sequence and the action it does.
type Binding struct {
	Seq    string
	Action Action
}

// Feature is what one feature of the reader contributes to the home keymap.
// Each feature registers itself from its own file.
type Feature struct {
	Name     string
	Bindings []Binding
	// Chords are bindings the reader looks up itself.
	Chords []Chord
}

// Chord is an action whose keys start with the key of After: the reader reads
// the key following After's and finds the chord, so After's binding does not
// hide it.
type Chord struct {
	Action, After Action
}

var features []Feature

// Register adds a feature to the home keymap and returns a function that takes
// it out again, for tests that add a dummy. It does not check for clashes:
// Clashes does, and the tests must fail on one.
func Register(f Feature) (remove func()) {
	features = append(features, f)
	sort.SliceStable(features, func(i, j int) bool { return features[i].Name < features[j].Name })
	return func() {
		features = slices.DeleteFunc(features, func(g Feature) bool { return g.Name == f.Name })
	}
}

// Registered lists the features by name.
func Registered() []Feature { return slices.Clone(features) }

// Clashes lists the sequences bound by more than one feature, or twice by one.
func Clashes() []string {
	owners := map[string]int{}
	for _, f := range features {
		for _, b := range f.Bindings {
			owners[b.Seq]++
		}
	}
	var out []string
	for seq, n := range owners {
		if n > 1 {
			out = append(out, seq)
		}
	}
	sort.Strings(out)
	return out
}

// Home is the home preset: every registered binding. A clashing sequence keeps
// the first feature by name.
func Home() Keymap {
	km := Keymap{}
	for _, f := range features {
		for _, b := range f.Bindings {
			if _, taken := km[b.Seq]; !taken {
				km[b.Seq] = b.Action
			}
		}
	}
	return km
}
