package keys

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// ClashKind says how two bindings get in each other's way.
type ClashKind int

const (
	Duplicate ClashKind = iota // the same sequence is bound twice
	Prefix                     // a sequence is a whole binding and the start of a longer one
	Reserved                   // a digit from 1 to 9, which starts a count
)

// Clash is two bindings that cannot both work. Seq and Action are the first;
// for a Prefix clash Other is the longer sequence the matcher never reaches.
type Clash struct {
	Kind        ClashKind
	Seq         string
	Action      Action
	Other       string
	OtherAction Action
}

func (c Clash) String() string {
	switch {
	case c.Kind == Reserved:
		return fmt.Sprintf("%q (%s) is reserved: digits typed before a key are a count", c.Seq, c.Action)
	case c.Kind == Prefix:
		return fmt.Sprintf("%q (%s) is the start of %q (%s), so %q can never be reached", c.Seq, c.Action, c.Other, c.OtherAction, c.Other)
	case c.Action == c.OtherAction:
		return fmt.Sprintf("%q is listed twice for %s", c.Seq, c.Action)
	}
	return fmt.Sprintf("%q is bound to both %s and %s", c.Seq, c.Action, c.OtherAction)
}

// Bindings lists km as bindings ordered by sequence.
func Bindings(km Keymap) []Binding {
	out := make([]Binding, 0, len(km))
	for seq, a := range km {
		out = append(out, Binding{seq, a})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

// Check lists every clash among bs, ordered by sequence. The matcher lets a
// complete binding win over a longer one, so a prefix clash hides the longer,
// unless the longer one is a chord of the shorter's action.
func Check(bs []Binding) []Clash {
	var chords []Chord
	for _, f := range features {
		chords = append(chords, f.Chords...)
	}
	sorted := slices.Clone(bs)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Seq < sorted[j].Seq })
	var out []Clash
	for i, b := range sorted {
		if len(b.Seq) == 1 && b.Seq[0] >= '1' && b.Seq[0] <= '9' {
			out = append(out, Clash{Kind: Reserved, Seq: b.Seq, Action: b.Action})
		}
		if i > 0 && sorted[i-1].Seq == b.Seq {
			out = append(out, Clash{Duplicate, b.Seq, sorted[i-1].Action, "", b.Action})
			continue
		}
		for _, o := range sorted[i+1:] {
			if !strings.HasPrefix(o.Seq, b.Seq+" ") {
				break
			}
			if slices.Contains(chords, Chord{o.Action, b.Action}) {
				continue
			}
			out = append(out, Clash{Prefix, b.Seq, b.Action, o.Seq, o.Action})
		}
	}
	return out
}
