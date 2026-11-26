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

// maxColumn is the widest a column grows; a longer cell is cut.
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

// Lines draws the table in the window: the header and its rule stay on top
// while the rows below scroll, and Col is the first column shown.
func (t Table) Lines(v View) ([]Line, Max) {
	widths := make([]int, len(t.Header))
	for i := range widths {
		widths[i] = 1
	}
	for _, row := range append([][]string{t.Header}, t.Rows...) {
		for i, c := range row {
			widths[i] = min(max(widths[i], cond.StringWidth(c)), maxColumn)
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
	body := max(v.Height-2, 1)
	limit := Max{Row: max(len(t.Rows)-body, 0), Col: maxCol}
	col, row := min(max(v.Col, 0), limit.Col), min(max(v.Row, 0), limit.Row)

	draw := func(cells []string, class Class) Line {
		parts := make([]string, 0, len(widths)-col)
		for i := col; i < len(widths); i++ {
			parts = append(parts, fit(cells[i], widths[i], t.Align[i], v.marker()))
		}
		return clip(Line{{strings.Join(parts, sep), class}}, 0, v.Width, v.marker())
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

	out := []Line{draw(t.Header, Header), clip(Line{{strings.Join(rule, joint), Dim}}, 0, v.Width, v.marker())}
	for _, r := range t.Rows[min(row, len(t.Rows)):] {
		out = append(out, draw(r, Plain))
	}
	return out[:min(len(out), max(v.Height, 0))], limit
}
