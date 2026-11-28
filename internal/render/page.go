package render

import "strings"

// Line is one wrapped line of the page mode: its words, and the index of the
// current word on it, or -1 when the word is on another line. A line without
// words is the blank row between paragraphs.
//
// Row is a row drawn by the caller, a line of a block, and is padded to the
// width as it is; with Words empty and Row empty the line is blank.
type Line struct {
	Words []string
	Cur   int
	Row   string
}

// Page returns rows lines of width cells for the page mode. The line that
// holds the current word is drawn on row and the lines around it above and
// below, so the word stays on one row while the text moves. Rows with no line
// are blank, which is how the start and end of the document show. Without a
// current line the screen is blank.
//
// Words are separated by a space; a cell is kept free at each edge for the
// marker of a word at the edge of the line (so wrap to two cells less). The
// current word has the pivot style, or with the zero Style is wrapped in [ ],
// each bracket in place of the space beside it.
func Page(lines []Line, row, rows, width int, s Style) []string {
	out := make([]string, max(rows, 0))
	cur := -1
	for i, l := range lines {
		if l.Cur >= 0 {
			cur = i
			break
		}
	}
	for r := range out {
		i := cur + r - row
		if cur < 0 || i < 0 || i >= len(lines) {
			out[r] = strings.Repeat(" ", max(width, 0))
			continue
		}
		out[r] = pageLine(lines[i], width, s)
	}
	return out
}

func pageLine(l Line, width int, s Style) string {
	if width <= 0 {
		return ""
	}
	if l.Row != "" {
		return l.Row + strings.Repeat(" ", max(width-cond.StringWidth(l.Row), 0))
	}
	if len(l.Words) == 0 {
		return strings.Repeat(" ", width)
	}
	if width < 3 {
		// too narrow for separators: the current word alone, or the first
		w := max(l.Cur, 0)
		text := clipEnd(l.Words[w], width)
		pad := strings.Repeat(" ", width-cond.StringWidth(text))
		if l.Cur >= 0 {
			text = s.wrap(s.Pivot, text)
		}
		return text + pad
	}
	plain := s == Style{}
	mark := func(i int, open bool) string {
		switch {
		case !plain || l.Cur < 0 || i != l.Cur && i != l.Cur+1:
			return " "
		case open:
			return "["
		}
		return "]"
	}

	var b strings.Builder
	b.WriteString(mark(0, true))
	used, shown := 1, 0
	for i, w := range l.Words {
		sep := min(i, 1)
		// a line wrapped for a wider screen loses its tail rather than overflow
		room := width - 1 - used - sep
		if room <= 0 {
			break
		}
		if i > 0 {
			b.WriteString(mark(i, i == l.Cur))
		}
		w = clipEnd(w, room)
		used += sep + cond.StringWidth(w)
		shown = i + 1
		if i == l.Cur {
			w = s.wrap(s.Pivot, w)
		}
		b.WriteString(w)
	}
	b.WriteString(mark(shown, false))
	b.WriteString(strings.Repeat(" ", width-used-1))
	return b.String()
}
