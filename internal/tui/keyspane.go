package tui

import (
	"sort"
	"strings"
)

// keysLines lists the bindings of the keymap, a sequence and then what it
// does, filling each row from the left and wrapping to the next when full, so
// a column shows one a row and a wide row several.
func (m Model) keysLines(width, rows int) []string {
	seqs := make([]string, 0, len(m.keymap))
	for seq := range m.keymap {
		seqs = append(seqs, seq)
	}
	sort.Strings(seqs)
	out := make([]string, rows)
	row := 0
	for _, seq := range seqs {
		if row >= rows {
			break
		}
		entry := seq + " " + strings.ReplaceAll(string(m.keymap[seq]), "_", " ")
		switch {
		case out[row] == "":
			out[row] = entry
		case cellWidth(out[row])+2+cellWidth(entry) <= width:
			out[row] += "  " + entry
		default:
			row++
			if row < rows {
				out[row] = entry
			}
		}
	}
	for i := range out {
		out[i] = padCells(out[i], width)
	}
	return out
}

// keysPane is the keys row under the reader.
func (m Model) keysPane(width, rows int) []string { return m.keysLines(width, rows) }
