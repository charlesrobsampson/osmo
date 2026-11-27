package render

import "strings"

// Token returns the line for a long token shown in parts: the whole token, with
// the pivot letter of parts[cur] on PivotColumn(width). The pivot is picked by the
// part's own length. The other parts take the Context style. With the zero Style
// the part is wrapped in [ ], which take cells of their own. Text that does not fit
// is cut with an ellipsis; the pivot never moves.
func Token(parts []string, cur, width int, s Style) string {
	if width <= 0 {
		return ""
	}
	head, pv, tail := Split(parts[cur])
	if pv == "" || cond.StringWidth(pv) > width-PivotColumn(width) {
		return Pivot(parts[cur], width, s)
	}
	lead, trail := strings.Join(parts[:cur], ""), strings.Join(parts[cur+1:], "")
	if s == (Style{}) {
		lead += "["
		trail = "]" + trail
	}
	return tickerLine(lead, head, pv, tail, trail, width, s)
}

// ShiftRange is the least and the most Window can move a word that is wider than
// width: at the least the start of the word is in view, at the most its end.
// A word that fits has the range 0 to 0.
func ShiftRange(word string, width int) (lo, hi int) {
	before, pv, after := splitChars(clusters(word))
	return shiftRange(before, pv, after, width)
}

func shiftRange(before []string, pv string, after []string, width int) (lo, hi int) {
	col := PivotColumn(width)
	lo = min(0, col-cond.StringWidth(strings.Join(before, "")))
	hi = max(0, col+cond.StringWidth(pv)+cond.StringWidth(strings.Join(after, ""))-width)
	return lo, hi
}

// Window returns the line for a word moved shift cells to the left of where Pivot
// puts it, clamped to ShiftRange, so a word wider than the line can be read to its
// end by moving the window. Text cut off either side is marked with an ellipsis. A
// shift of 0 is Pivot.
func Window(word string, shift, width int, s Style) string {
	if width <= 0 {
		return ""
	}
	before, pv, after := splitChars(clusters(word))
	lo, hi := shiftRange(before, pv, after, width)
	shift = min(max(shift, lo), hi)
	if shift == 0 {
		return Pivot(word, width, s)
	}
	type cell struct {
		text, sgr string
		x, w      int
	}
	var cells []cell
	x := PivotColumn(width) - cond.StringWidth(strings.Join(before, "")) - shift
	add := func(sgr string, texts ...string) {
		for _, text := range texts {
			if text == "" {
				continue
			}
			c := cell{text, sgr, x, cond.StringWidth(text)}
			cells = append(cells, c)
			x += c.w
		}
	}
	add(s.Word, before...)
	add(s.Pivot, pv)
	add(s.Word, after...)

	var shown []cell
	for _, c := range cells {
		if c.x >= 0 && c.x+c.w <= width {
			shown = append(shown, c)
		}
	}
	cutLeft := len(cells) > 0 && cells[0].x < 0
	cutRight := len(cells) > 0 && cells[len(cells)-1].x+cells[len(cells)-1].w > width
	for cutLeft && len(shown) > 0 && shown[0].x < 1 {
		shown = shown[1:]
	}
	for cutRight && len(shown) > 0 && shown[len(shown)-1].x+shown[len(shown)-1].w > width-1 {
		shown = shown[:len(shown)-1]
	}

	var line strings.Builder
	used := 0
	if cutLeft {
		line.WriteString(s.wrap(s.Context, ellipsis))
		used = 1
	}
	for _, c := range shown {
		line.WriteString(strings.Repeat(" ", c.x-used))
		line.WriteString(s.wrap(c.sgr, c.text))
		used = c.x + c.w
	}
	if cutRight && used < width {
		line.WriteString(strings.Repeat(" ", max(width-1-used, 0)))
		line.WriteString(s.wrap(s.Context, ellipsis))
		used = width
	}
	line.WriteString(strings.Repeat(" ", width-used))
	return line.String()
}
