package block

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi/kitty"
)

// chunkSize is the most base64 bytes the protocol allows in one escape.
const chunkSize = 4096

// maxCells is how many rows or columns the protocol can number: the diacritics
// table has more, but this is more than any terminal is wide.
const maxCells = 255

// MaxImageID is the largest id: the id is carried to the placeholder cells in
// a 256-color foreground, so it has to fit there.
const MaxImageID = 255

const (
	apc = "\x1b_G"
	st  = "\x1b\\"
)

// Transmit stores png in the terminal under id, without showing it. Control
// keys go on the first chunk only. q=2 keeps the terminal from answering into
// the keyboard input.
func Transmit(id int, png []byte) string {
	data := base64.StdEncoding.EncodeToString(png)
	var sb strings.Builder
	for first := true; ; first = false {
		n := min(len(data), chunkSize)
		more := 0
		if n < len(data) {
			more = 1
		}
		sb.WriteString(apc)
		if first {
			fmt.Fprintf(&sb, "a=t,f=100,i=%d,q=2,", id)
		}
		fmt.Fprintf(&sb, "m=%d;%s%s", more, data[:n], st)
		if data = data[n:]; more == 0 {
			return sb.String()
		}
	}
}

// Place lays image id over cols by rows cells as a virtual placement: the
// image shows wherever the placeholder cells from Placeholders are drawn, so it
// moves with the text and the renderer's redraws cannot wipe it.
func Place(id, cols, rows int) string {
	return fmt.Sprintf("%sa=p,U=1,i=%d,c=%d,r=%d,q=2%s", apc, id, cols, rows, st)
}

// Delete removes image id with its placements and frees its data.
func Delete(id int) string {
	return fmt.Sprintf("%sa=d,d=I,i=%d,q=2%s", apc, id, st)
}

// Placeholders is the cells that show image id placed with Place, a row each.
func Placeholders(id, cols, rows int) []string {
	cols = min(cols, maxCells)
	out := make([]string, rows)
	for r := range out {
		var sb strings.Builder
		fmt.Fprintf(&sb, "\x1b[38;5;%dm", id)
		for c := 0; c < cols; c++ {
			sb.WriteRune(kitty.Placeholder)
			sb.WriteRune(kitty.Diacritic(r))
			sb.WriteRune(kitty.Diacritic(c))
		}
		sb.WriteString("\x1b[39m")
		out[r] = sb.String()
	}
	return out
}

// Fit is the size in cells of a w by h pixel image that fits maxCols by
// maxRows, keeping its shape. A cell is taken as twice as tall as wide.
func Fit(w, h, maxCols, maxRows int) (cols, rows int) {
	maxCols = min(maxCols, maxCells)
	maxRows = min(maxRows, maxCells)
	if w <= 0 || h <= 0 || maxCols <= 0 || maxRows <= 0 {
		return 0, 0
	}
	// Compare w/maxCols with h/(2*maxRows) without dividing.
	if w*maxRows*2 >= h*maxCols {
		cols = maxCols
		rows = max((h*cols+w)/(2*w), 1)
		return cols, min(rows, maxRows)
	}
	rows = maxRows
	cols = max((w*rows*2+h/2)/h, 1)
	return min(cols, maxCols), rows
}
