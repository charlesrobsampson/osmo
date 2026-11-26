package render

import "strings"

// Scroll returns rows lines of width cells for the scroll mode: cur with its
// pivot on PivotColumn(width) on row, the words before it on the rows above
// (the nearest on row-1) and the words after it on the rows below. Context
// that does not fit in the rows is left out, and rows with no word are blank,
// which is how the start and end of the document show.
//
// Every context word has its own pivot letter on the same column, in the
// Context style, so the words line up like the ticker's. Only cur is marked in
// plain text, with [ ].
func Scroll(before []string, cur string, after []string, row, rows, width int, s Style) []string {
	out := make([]string, max(rows, 0))
	if rows <= 0 {
		return out
	}
	row = min(max(row, 0), rows-1)
	context := Style{Word: s.Context, Pivot: s.Context}
	blank := strings.Repeat(" ", max(width, 0))
	for r := range out {
		switch i := r - row; {
		case i == 0:
			out[r] = Ticker(nil, cur, nil, width, s)
		case i < 0 && -i <= len(before):
			out[r] = Pivot(before[len(before)+i], width, context)
		case i > 0 && i <= len(after):
			out[r] = Pivot(after[i-1], width, context)
		default:
			out[r] = blank
		}
	}
	return out
}
