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
// shortest of its keys. The full help adds note, which says when the key works;
// the narrow keys pane has no room for it.
type keyEntry struct {
	sortKey, text, note string
}

// keyGroups lists the active keymap by feature, one entry per action even on
// several keys, entries sorted by their shortest key.
func (m Model) keyGroups() []keyGroup {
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
	for act, seqs := range seqsOf {
		sortSeqs(seqs)
		entry := keyEntry{sortKey: seqs[0], text: strings.Join(seqs, " or ") + " " + strings.ReplaceAll(string(act), "_", " ")}
		switch act {
		case keys.Reply:
			entry.note = "opens your editor: needs $VISUAL or $EDITOR"
		case keys.ReplyInline:
			entry.note = "one line in place: works with any agent"
		}
		name, ok := groupOf[act]
		if !ok {
			name = otherGroup
		}
		at := slices.IndexFunc(groups, func(g keyGroup) bool { return g.name == name })
		groups[at].entries = append(groups[at].entries, entry)
	}
	groups = slices.DeleteFunc(groups, func(g keyGroup) bool { return len(g.entries) == 0 })
	byKey := func(a, b keyEntry) int { return cmp.Compare(a.sortKey, b.sortKey) }
	for _, g := range groups {
		slices.SortFunc(g.entries, byKey)
	}
	return groups
}

// sortSeqs puts the shortest key first, the order an entry lists them in.
func sortSeqs(seqs []string) {
	slices.SortFunc(seqs, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
}

// keysOf is the keys the keymap has for a, shortest first.
func (m Model) keysOf(a keys.Action) []string {
	var seqs []string
	for seq, act := range m.keymap {
		if act == a {
			seqs = append(seqs, seq)
		}
	}
	sortSeqs(seqs)
	return seqs
}

// keysHint is the keys row of the presets that have one: where the whole list is.
func (m Model) keysHint(width, rows int) []string {
	out := make([]string, rows)
	for i := range out {
		out[i] = padCells("", width)
	}
	if seqs := m.keysOf(keys.Help); rows > 0 && len(seqs) > 0 {
		out[0] = padCells(cond.Truncate(strings.Join(seqs, " or ")+" for all keys", width, ellipsis), width)
	}
	return out
}

// keysLines fills each row from the left with the entries of keyGroups and
// wraps to the next when full, so a column shows one entry a row and a wide row
// several. A group starts a new row with its name, on the same row as its first
// entries; when the rows run out the last groups are cut.
func (m Model) keysLines(width, rows int) []string {
	lines := flow(m.keyGroups(), width)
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
