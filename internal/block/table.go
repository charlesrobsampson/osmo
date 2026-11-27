package block

import "strings"

// Align is how a table column lines its cells up.
type Align int

const (
	AlignNone Align = iota
	AlignLeft
	AlignRight
	AlignCenter
)

// maxColumn is the widest a column grows; a longer cell wraps onto more lines.
const maxColumn = 24

// Table is a Markdown table.
type Table struct {
	Header []string
	Rows   [][]string
	Align  []Align
}

// ParseTable reads the source lines doc.Block holds for a table. Rows with
// fewer cells than the header get empty ones, and cells past the header's are
// dropped, as Markdown does.
func ParseTable(raw string) Table {
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(raw, "\r\n"), "\n") {
		lines = append(lines, strings.TrimSpace(l))
	}
	t := Table{Header: splitRow(lines[0])}
	n := len(t.Header)
	t.Align = make([]Align, n)
	if len(lines) > 1 {
		for i, d := range splitRow(lines[1]) {
			if i >= n {
				break
			}
			left, right := strings.HasPrefix(d, ":"), strings.HasSuffix(d, ":")
			switch {
			case left && right:
				t.Align[i] = AlignCenter
			case left:
				t.Align[i] = AlignLeft
			case right:
				t.Align[i] = AlignRight
			}
		}
	}
	for _, l := range lines[min(2, len(lines)):] {
		row := splitRow(l)
		for len(row) < n {
			row = append(row, "")
		}
		t.Rows = append(t.Rows, row[:n])
	}
	return t
}

// splitRow cuts a table row at its bars, not at an escaped one.
func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			cur.WriteByte('|')
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
		default:
			cur.WriteByte(line[i])
		}
	}
	if rest := strings.TrimSpace(cur.String()); rest != "" || len(cells) == 0 {
		cells = append(cells, rest)
	}
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(c, "\t", " ")
	}
	return cells
}

// wrap breaks s into lines of at most w cells, at spaces where it can and in
// the middle of a word where it cannot, never inside a wide character.
func wrap(s string, w int) []string {
	var lines []string
	cur, curW := "", 0
	flush := func() {
		lines = append(lines, cur)
		cur, curW = "", 0
	}
	for _, word := range strings.Fields(s) {
		ww := cond.StringWidth(word)
		if curW > 0 && curW+1+ww > w {
			flush()
		}
		if curW > 0 {
			cur, curW = cur+" ", curW+1
		}
		if ww <= w {
			cur, curW = cur+word, curW+ww
			continue
		}
		for _, c := range cells(Line{{word, Plain}}) {
			if curW > 0 && curW+c.w > w {
				flush()
			}
			cur, curW = cur+c.text, curW+c.w
		}
	}
	if cur != "" || len(lines) == 0 {
		flush()
	}
	return lines
}

// Lines draws the table in the window: the header and its rule stay on top
// while the rows below scroll a line at a time, and Col is the first column
// shown. A cell wider than its column wraps, so the row takes more lines.
func (t Table) Lines(v View) ([]Line, Max) {
	widths := make([]int, len(t.Header))
	for i := range widths {
		widths[i] = 1
	}
	capWidth := min(maxColumn, max(v.Width, 1))
	for _, row := range append([][]string{t.Header}, t.Rows...) {
		for i, c := range row {
			widths[i] = min(max(widths[i], cond.StringWidth(c)), capWidth)
		}
	}
	sep := " " + v.vbar() + " "

	// The first column that, with all after it, fits: scrolling further would
	// leave blank space.
	maxCol, used := len(widths)-1, widths[len(widths)-1]
	for maxCol > 0 && used+cond.StringWidth(sep)+widths[maxCol-1] <= v.Width {
		maxCol--
		used += cond.StringWidth(sep) + widths[maxCol]
	}
	if used > v.Width {
		maxCol = len(widths) - 1
	}
	col := min(max(v.Col, 0), maxCol)

	draw := func(cells []string, class Class) []Line {
		wrapped := make([][]string, len(cells))
		height := 1
		for i, c := range cells {
			wrapped[i] = wrap(c, widths[i])
			height = max(height, len(wrapped[i]))
		}
		out := make([]Line, height)
		for j := range out {
			parts := make([]string, 0, len(widths)-col)
			for i := col; i < len(widths); i++ {
				part := ""
				if j < len(wrapped[i]) {
					part = wrapped[i][j]
				}
				parts = append(parts, fit(part, widths[i], t.Align[i], v.marker()))
			}
			out[j] = clip(Line{{strings.Join(parts, sep), class}}, 0, v.Width, v.marker())
		}
		return out
	}
	rule := make([]string, 0, len(widths)-col)
	dash, cross := "-", "+"
	if v.Unicode {
		dash, cross = "─", "┼"
	}
	for i := col; i < len(widths); i++ {
		rule = append(rule, strings.Repeat(dash, widths[i]))
	}
	joint := dash + cross + dash

	out := append(draw(t.Header, Header), clip(Line{{strings.Join(rule, joint), Dim}}, 0, v.Width, v.marker()))
	var rows []Line
	for _, r := range t.Rows {
		rows = append(rows, draw(r, Plain)...)
	}
	body := max(v.Height-len(out), 1)
	limit := Max{Row: max(len(rows)-body, 0), Col: maxCol}
	out = append(out, rows[min(max(v.Row, 0), limit.Row):]...)
	return out[:min(len(out), max(v.Height, 0))], limit
}
