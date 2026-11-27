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

// layoutPanes are the panes that rows list once each, across all the rows.
var layoutPanes = []string{"keys", "reader", "stats", "tree"}

var naturalRows = [][]string{naturalRow, {"keys"}}

// growPanes are the panes whose size an arrangement can change.
var growPanes = []string{"tree", "stats", "keys"}

// heightPanes are the panes a row's height can be saved under: any of them.
var heightPanes = layoutPanes

// maxGrow keeps a saved size change within what any screen could use.
const maxGrow = 1000

// Arrangement is where the reader put the panes, beside the preset, and the
// cells a pane was made bigger or smaller by. The zero value is the preset as
// it is; a nil *Arrangement says the same.
//
// Rows lists the panes of each row, top to bottom and left to right. Files
// written before panes could leave their row say the same with Row, the order
// of the reader, tree and stats across one row, and KeysTop, whether the keys
// row is above it; they are still read, and written when they say it all. Grow
// is the change in a pane's width and Tall the change in the height of a pane
// alone in its row (the keys' height is Grow["keys"] in those files). Height
// is the height in cells of a row that has other panes, under the pane that
// was resized; files from before it do not have it.
type Arrangement struct {
	Rows    [][]string     `json:"rows,omitempty"`
	Row     []string       `json:"row,omitempty"`
	KeysTop bool           `json:"keys_top,omitempty"`
	Grow    map[string]int `json:"grow,omitempty"`
	Tall    map[string]int `json:"tall,omitempty"`
	Height  map[string]int `json:"height,omitempty"`
}

func nonZero(m map[string]int) map[string]int {
	var out map[string]int
	for pane, cells := range m {
		if cells != 0 {
			if out == nil {
				out = map[string]int{}
			}
			out[pane] = cells
		}
	}
	return out
}

// normal is a without the entries that say nothing, or nil when none are left,
// so that two arrangements that look the same compare the same.
func (a *Arrangement) normal() *Arrangement {
	if a == nil {
		return nil
	}
	n := &Arrangement{Row: slices.Clone(a.Row), KeysTop: a.KeysTop, Grow: nonZero(a.Grow), Tall: nonZero(a.Tall), Height: nonZero(a.Height)}
	for _, row := range a.Rows {
		n.Rows = append(n.Rows, slices.Clone(row))
	}
	if slices.Equal(n.Row, naturalRow) {
		n.Row = nil
	}
	// Without rows a file's grow.keys is the keys' height, so rows stay when it is a width.
	if slices.EqualFunc(n.Rows, naturalRows, slices.Equal) && n.Grow["keys"] == 0 {
		n.Rows = nil
	}
	if n.Rows == nil && n.Row == nil && !n.KeysTop && n.Grow == nil && n.Tall == nil && n.Height == nil {
		return nil
	}
	return n
}

// problem says what is wrong with an arrangement, or "".
func (a *Arrangement) problem() string {
	if a == nil {
		return ""
	}
	if len(a.Rows) > 0 {
		var listed []string
		for _, row := range a.Rows {
			if len(row) == 0 {
				return "rows must not have an empty row"
			}
			listed = append(listed, row...)
		}
		if !slices.Equal(slices.Sorted(slices.Values(listed)), layoutPanes) {
			return "rows must list " + strings.Join(slices.Sorted(slices.Values(layoutPanes)), ", ") + " once each"
		}
		if len(a.Row) > 0 || a.KeysTop {
			return "rows replaces row and keys_top; give one or the other"
		}
	}
	if len(a.Row) > 0 {
		if sorted := slices.Sorted(slices.Values(a.Row)); !slices.Equal(sorted, slices.Sorted(slices.Values(rowPanes))) {
			return "row must list " + strings.Join(rowPanes, ", ") + " once each"
		}
	}
	for member, sizes := range map[string]map[string]int{"grow": a.Grow, "tall": a.Tall} {
		for pane, cells := range sizes {
			switch {
			case !slices.Contains(growPanes, pane):
				return fmt.Sprintf("%s: %q is not one of %s", member, pane, strings.Join(growPanes, ", "))
			case cells < -maxGrow || cells > maxGrow:
				return fmt.Sprintf("%s.%s: %d is out of range: must be from %d to %d", member, pane, cells, -maxGrow, maxGrow)
			}
		}
	}
	for pane, cells := range a.Height {
		switch {
		case !slices.Contains(heightPanes, pane):
			return fmt.Sprintf("height: %q is not one of %s", pane, strings.Join(heightPanes, ", "))
		case cells < 1 || cells > maxGrow:
			return fmt.Sprintf("height.%s: %d is out of range: must be from 1 to %d", pane, cells, maxGrow)
		}
	}
	return ""
}

// jsonText is the arrangement as a JSON object, written the way the template
// writes lists; members that say nothing are left out.
func (a *Arrangement) jsonText() string {
	n := a.normal()
	var members []string
	if n != nil && n.Rows != nil {
		rows := make([]string, len(n.Rows))
		for i, row := range n.Rows {
			rows[i] = jsonList(row)
		}
		members = append(members, `"rows": [`+strings.Join(rows, ", ")+"]")
	}
	if n != nil && n.Row != nil {
		members = append(members, `"row": `+jsonList(n.Row))
	}
	if n != nil && n.KeysTop {
		members = append(members, `"keys_top": true`)
	}
	for _, sizes := range []struct {
		name  string
		by    map[string]int
		panes []string
	}{{"grow", n.grown(), growPanes}, {"tall", n.tall(), growPanes}, {"height", n.height(), heightPanes}} {
		var cells []string
		for _, pane := range sizes.panes {
			if v, ok := sizes.by[pane]; ok {
				cells = append(cells, fmt.Sprintf("%q: %d", pane, v))
			}
		}
		if len(cells) > 0 {
			members = append(members, fmt.Sprintf("%q: {%s}", sizes.name, strings.Join(cells, ", ")))
		}
	}
	return "{" + strings.Join(members, ", ") + "}"
}

func (a *Arrangement) grown() map[string]int {
	if a == nil {
		return nil
	}
	return a.Grow
}

func (a *Arrangement) height() map[string]int {
	if a == nil {
		return nil
	}
	return a.Height
}

func (a *Arrangement) tall() map[string]int {
	if a == nil {
		return nil
	}
	return a.Tall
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
		return nil, &Error{Line: line, Key: key, Msg: "want an object with rows, grow, tall and height (or row and keys_top): " + err.Error()}
	}
	if msg := a.problem(); msg != "" {
		return nil, &Error{Line: line, Key: key, Msg: msg}
	}
	return a.normal(), nil
}
