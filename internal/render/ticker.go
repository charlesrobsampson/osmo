package render

import "strings"

// Ticker returns the line for the ticker mode: cur with its pivot letter on
// PivotColumn(width), the words before it to the left and the words after it to
// the right, padded to width cells. Context that does not fit is cut with an
// ellipsis; the pivot never moves. With the zero Style, which has no color to
// mark the word with, cur is wrapped in [ ], each bracket in place of the space
// beside it.
func Ticker(before []string, cur string, after []string, width int, s Style) string {
	if width <= 0 {
		return ""
	}
	col := PivotColumn(width)
	head, pv, tail := Split(cur)
	if pv == "" || cond.StringWidth(pv) > width-col {
		return Pivot(cur, width, s)
	}
	lead, trail := strings.Join(before, " "), strings.Join(after, " ")
	switch {
	case s == Style{}:
		lead += "["
		trail = "]" + trail
	case lead != "":
		lead += " "
	}
	if s != (Style{}) && trail != "" {
		trail = " " + trail
	}
	return tickerLine(lead, head, pv, tail, trail, width, s)
}

// tickerLine lays out the text before and after a pivot character: lead and head
// to its left, tail and trail to its right. Context that does not fit is cut with
// an ellipsis; the pivot stays on PivotColumn(width).
func tickerLine(lead, head, pv, tail, trail string, width int, s Style) string {
	col := PivotColumn(width)
	head = clipStart(head, col)
	lead = clipStart(lead, col-cond.StringWidth(head))
	rest := width - col - cond.StringWidth(pv)
	tail = clipEnd(tail, rest)
	trail = clipEnd(trail, rest-cond.StringWidth(tail))

	var line strings.Builder
	line.WriteString(strings.Repeat(" ", col-cond.StringWidth(lead)-cond.StringWidth(head)))
	line.WriteString(s.wrap(s.Context, lead))
	line.WriteString(s.wrap(s.Word, head))
	line.WriteString(s.wrap(s.Pivot, pv))
	line.WriteString(s.wrap(s.Word, tail))
	line.WriteString(s.wrap(s.Context, trail))
	line.WriteString(strings.Repeat(" ", rest-cond.StringWidth(tail)-cond.StringWidth(trail)))
	return line.String()
}
