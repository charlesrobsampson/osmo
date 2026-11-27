package config

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

const arrangeKey = "arrange"

// rowPanes are the panes of the row, which a saved row lists once each; the
// presets put them in the order tree, reader, stats.
var rowPanes = []string{"reader", "tree", "stats"}

var naturalRow = []string{"tree", "reader", "stats"}

// growPanes are the panes whose size an arrangement can change.
var growPanes = []string{"tree", "stats", "keys"}

// maxGrow keeps a saved size change within what any screen could use.
const maxGrow = 1000

// Arrangement is where the reader put the panes, beside the preset: the order
// of the reader, tree and stats across the row, whether the keys row is above
// the panes, and the cells a pane was made bigger or smaller by. The zero
// value is the preset as it is; a nil *Arrangement says the same.
type Arrangement struct {
	Row     []string       `json:"row,omitempty"`
	KeysTop bool           `json:"keys_top,omitempty"`
	Grow    map[string]int `json:"grow,omitempty"`
}

// normal is a without the entries that say nothing, or nil when none are left,
// so that two arrangements that look the same compare the same.
func (a *Arrangement) normal() *Arrangement {
	if a == nil {
		return nil
	}
	n := &Arrangement{Row: slices.Clone(a.Row), KeysTop: a.KeysTop}
	if slices.Equal(n.Row, naturalRow) {
		n.Row = nil
	}
	for pane, cells := range a.Grow {
		if cells != 0 {
			if n.Grow == nil {
				n.Grow = map[string]int{}
			}
			n.Grow[pane] = cells
		}
	}
	if n.Row == nil && !n.KeysTop && n.Grow == nil {
		return nil
	}
	return n
}

// problem says what is wrong with an arrangement, or "".
func (a *Arrangement) problem() string {
	if a == nil {
		return ""
	}
	if len(a.Row) > 0 {
		if sorted := slices.Sorted(slices.Values(a.Row)); !slices.Equal(sorted, slices.Sorted(slices.Values(rowPanes))) {
			return "row must list " + strings.Join(rowPanes, ", ") + " once each"
		}
	}
	for pane, cells := range a.Grow {
		switch {
		case !slices.Contains(growPanes, pane):
			return fmt.Sprintf("grow: %q is not one of %s", pane, strings.Join(growPanes, ", "))
		case cells < -maxGrow || cells > maxGrow:
			return fmt.Sprintf("grow.%s: %d is out of range: must be from %d to %d", pane, cells, -maxGrow, maxGrow)
		}
	}
	return ""
}

// jsonText is the arrangement as a JSON object, written the way the template
// writes lists; members that say nothing are left out.
func (a *Arrangement) jsonText() string {
	n := a.normal()
	var members []string
	if n != nil && n.Row != nil {
		members = append(members, `"row": `+jsonList(n.Row))
	}
	if n != nil && n.KeysTop {
		members = append(members, `"keys_top": true`)
	}
	if n != nil && n.Grow != nil {
		var cells []string
		for _, pane := range growPanes {
			if v, ok := n.Grow[pane]; ok {
				cells = append(cells, fmt.Sprintf("%q: %d", pane, v))
			}
		}
		members = append(members, `"grow": {`+strings.Join(cells, ", ")+"}")
	}
	return "{" + strings.Join(members, ", ") + "}"
}

// readArrange reads the value of an arrangement member; the key is its name
// for errors.
func readArrange(dec *json.Decoder, text []byte, key string, line int) (*Arrangement, error) {
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, syntaxError(text, err, key)
	}
	var a Arrangement
	one := json.NewDecoder(strings.NewReader(string(raw)))
	one.DisallowUnknownFields()
	if err := one.Decode(&a); err != nil {
		return nil, &Error{Line: line, Key: key, Msg: "want an object with row, keys_top and grow: " + err.Error()}
	}
	if msg := a.problem(); msg != "" {
		return nil, &Error{Line: line, Key: key, Msg: msg}
	}
	return a.normal(), nil
}
