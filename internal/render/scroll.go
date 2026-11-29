package render

import "strings"

// Scroll returns rows lines of width cells for the scroll mode: cur with its
// pivot on PivotColumn(width) on row, the words before it on the rows above
// (the nearest on row-1) and the words after it on the rows below. Context
// that does not fit in the rows is left out, and rows with no word are blank,
// which is how the start and end of the document show.
//
// Every context word has its own pivot letter on the same column, in the
// Context style, so the words line up like the ticker's. cur is flanked by
// focusMark, in color and in plain text alike; context words are never marked.
func Scroll(before []string, cur string, after []string, row, rows, width int, s Style) []string {
	context := Style{Word: s.Context, Pivot: s.Context}
	flat := func(words []string) []string {
		out := make([]string, len(words))
		for i, w := range words {
			out[i] = Pivot(w, width, context)
		}
		return out
	}
	return ScrollRows(flat(before), cur, flat(after), row, rows, width, s)
}

// ScrollRows is Scroll for context already drawn a row each, so a caller can
// put the rows of a block between the words. before is in reading order, the
// nearest to cur last; cur is drawn, and the rows around it are padded to width.
func ScrollRows(before []string, cur string, after []string, row, rows, width int, s Style) []string {
	out := make([]string, max(rows, 0))
	if rows <= 0 {
		return out
	}
	row = min(max(row, 0), rows-1)
	blank := strings.Repeat(" ", max(width, 0))
	pad := func(l string) string { return l + strings.Repeat(" ", max(width-cond.StringWidth(l), 0)) }
	for r := range out {
		switch i := r - row; {
		case i == 0:
			out[r] = focus(cur, width, s)
		case i < 0 && -i <= len(before):
			out[r] = pad(before[len(before)+i])
		case i > 0 && i <= len(after):
			out[r] = pad(after[i-1])
		default:
			out[r] = blank
		}
	}
	return out
}

// focus is cur between em dashes with its pivot on PivotColumn(width). A dash
// with no room beside the word is left out instead of being cut to an ellipsis.
func focus(cur string, width int, s Style) string {
	col := PivotColumn(width)
	head, pv, tail := Split(cur)
	if pv == "" || cond.StringWidth(pv) > width-col {
		return Pivot(cur, width, s)
	}
	dash := s
	dash.Context = s.Guide
	lead, trail := "", ""
	if col-cond.StringWidth(head) >= 2 {
		lead = focusMark + " "
	}
	if width-col-cond.StringWidth(pv)-cond.StringWidth(tail) >= 2 {
		trail = " " + focusMark
	}
	return tickerLine(lead, head, pv, tail, trail, width, dash)
}
