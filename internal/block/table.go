package block

import (
	"slices"
	"strings"
)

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

// minColumn is the narrowest a column is squeezed to so the table fits the
// reader; below it a cell breaks every few letters, and the table scrolls
// sideways instead.
const minColumn = 4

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
// the middle of a word where it cannot, never inside a wide character. A cell
// that fits is left as it is; a wrapped one has its runs of spaces made single.
func wrap(s string, w int) []string {
	if cond.StringWidth(s) <= w {
		return []string{s}
	}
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
// shown. A cell wider than its column wraps, so the row takes more lines,
// unless NoWrap cuts it. The widest columns narrow until the table fits the
// width, and it scrolls sideways only when the columns do not fit even at
// minColumn.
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

	// Narrowing only helps when it makes the table fit; a table that must scroll
	// anyway keeps its columns, so each scrolled column is as readable as it can be.
	narrowed := slices.Clone(widths)
	total := cond.StringWidth(sep) * (len(narrowed) - 1)
	for _, w := range narrowed {
		total += w
	}
	for total > v.Width {
		widest := 0
		for i, w := range narrowed {
			if w > narrowed[widest] {
				widest = i
			}
		}
		if narrowed[widest] <= minColumn {
			break
		}
		narrowed[widest]--
		total--
	}
	if total <= v.Width {
		widths = narrowed
	}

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

	cut := false
	draw := func(cells []string, class Class) []Line {
		wrapped := make([][]string, len(cells))
		height := 1
		for i, c := range cells {
			wrapped[i] = []string{c}
			if v.NoWrap && cond.StringWidth(c) > widths[i] {
				cut = true
			}
			if !v.NoWrap {
				wrapped[i] = wrap(c, widths[i])
			}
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

	head := append(draw(t.Header, Header), clip(Line{{strings.Join(rule, joint), Dim}}, 0, v.Width, v.marker()))
	var rows []Line
	for _, r := range t.Rows {
		rows = append(rows, draw(r, Plain)...)
	}
	// A header that would leave no row in view scrolls with the rows instead
	// of staying on top, so every cell can still be brought into view.
	pinned := head
	if len(head) >= v.Height {
		pinned, rows = nil, append(head, rows...)
	}
	limit := Max{Row: max(len(rows)-max(v.Height-len(pinned), 1), 0), Col: maxCol, Cut: cut}
	out := append(pinned, rows[min(max(v.Row, 0), limit.Row):]...)
	return out[:min(len(out), max(v.Height, 0))], limit
}
