package tui

import (
	"cmp"
	"slices"
	"strings"

	"github.com/charlesrobsampson/osmo/internal/keys"
)

// otherGroup holds bound actions that no feature registered.
const otherGroup = "other"

type keyGroup struct {
	name    string
	entries []keyEntry
}

// keyEntry is one action: the text on screen and the key it sorts by, the
// shortest of its keys.
type keyEntry struct {
	sortKey, text string
}

// keysLines lists the active keymap by feature, filling each row from the left
// and wrapping to the next when full, so a column shows one entry a row and a
// wide row several. An action on several keys is one entry. A group starts a
// new row with its name; when the pane is too short for every group the names
// are dropped, so the rows hold bindings and the last ones are cut.
func (m Model) keysLines(width, rows int) []string {
	groupOf := map[keys.Action]string{}
	var groups []keyGroup
	for _, f := range keys.Registered() {
		groups = append(groups, keyGroup{name: f.Name})
		for _, b := range f.Bindings {
			groupOf[b.Action] = f.Name
		}
	}
	groups = append(groups, keyGroup{name: otherGroup})

	seqsOf := map[keys.Action][]string{}
	for seq, act := range m.keymap {
		seqsOf[act] = append(seqsOf[act], seq)
	}
	var flat keyGroup
	for act, seqs := range seqsOf {
		slices.SortFunc(seqs, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
		entry := keyEntry{seqs[0], strings.Join(seqs, " or ") + " " + strings.ReplaceAll(string(act), "_", " ")}
		name, ok := groupOf[act]
		if !ok {
			name = otherGroup
		}
		at := slices.IndexFunc(groups, func(g keyGroup) bool { return g.name == name })
		groups[at].entries = append(groups[at].entries, entry)
		flat.entries = append(flat.entries, entry)
	}
	groups = slices.DeleteFunc(groups, func(g keyGroup) bool { return len(g.entries) == 0 })
	byKey := func(a, b keyEntry) int { return cmp.Compare(a.sortKey, b.sortKey) }
	slices.SortFunc(flat.entries, byKey)
	for _, g := range groups {
		slices.SortFunc(g.entries, byKey)
	}

	lines := flow(groups, width)
	if len(lines) > rows {
		lines = flow([]keyGroup{flat}, width)
	}
	out := make([]string, rows)
	for i := range out {
		if i < len(lines) {
			out[i] = lines[i]
		}
		out[i] = padCells(out[i], width)
	}
	return out
}

// flow fills rows with the entries of each group, a group starting on a new
// row after its name, and continuation rows indented under it.
func flow(groups []keyGroup, width int) []string {
	var lines []string
	for _, g := range groups {
		row, indent := "", ""
		if g.name != "" {
			row, indent = g.name+":", "  "
		}
		for _, e := range g.entries {
			entry := e.text
			switch {
			case row == "":
				row = cond.Truncate(entry, width, ellipsis)
			case cellWidth(row)+2+cellWidth(entry) <= width:
				row += "  " + entry
			default:
				lines = append(lines, row)
				row = indent + cond.Truncate(entry, max(width-len(indent), 0), ellipsis)
			}
		}
		if row != "" {
			lines = append(lines, row)
		}
	}
	return lines
}
