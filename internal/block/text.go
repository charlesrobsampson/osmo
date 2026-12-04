package block

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// Class is what a Span is, for the screen to color.
type Class int

const (
	Plain Class = iota
	Keyword
	String
	Comment
	Number
	Header
	Dim
)

// Span is a run of text of one Class.
type Span struct {
	Text  string
	Class Class
}

// Line is one row of a rendered block.
type Line []Span

func (l Line) String() string {
	var sb strings.Builder
	for _, s := range l {
		sb.WriteString(s.Text)
	}
	return sb.String()
}

// View is the window a block is drawn in. Row and Col are the first row and the
// first column of a table and the first row (a display row, for wrapped code)
// shown; they are clamped to Max.
type View struct {
	Width, Height int
	Row, Col      int
	Unicode       bool // box-drawing borders and an ellipsis; off, ASCII only
	NoWrap        bool // a table cell too wide for its column, and a code line too wide, is cut, never wrapped
}

// Max is the last Row and Col that still fill the window.
//
// Cut says text is hidden that scrolling cannot bring in: a table cell cut
// to its column because the view says not to wrap.
type Max struct {
	Row, Col int
	Cut      bool
}

func (v View) marker() string {
	if v.Unicode {
		return "…"
	}
	return "~"
}

func (v View) vbar() string {
	if v.Unicode {
		return "│"
	}
	return "|"
}

// cond counts ambiguous-width characters as narrow, as the rest of osmo does.
var cond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

// cell is one character of a line with the cells it takes.
type cell struct {
	text  string
	class Class
	w     int
}

func cells(l Line) []cell {
	var out []cell
	for _, s := range l {
		for _, r := range s.Text {
			w := cond.RuneWidth(r)
			if w == 0 && len(out) > 0 {
				out[len(out)-1].text += string(r)
				continue
			}
			out = append(out, cell{string(r), s.Class, w})
		}
	}
	return out
}

func width(l Line) int {
	n := 0
	for _, c := range cells(l) {
		n += c.w
	}
	return n
}

// clip is the width cells of l starting at cell from. A character cut by an
// edge becomes a space, and what is hidden is marked in its edge cell: on the
// left when from is past the start, on the right when the line goes on.
func clip(l Line, from, width int, marker string) Line {
	if width <= 0 {
		return nil
	}
	var out []cell
	pos, used := 0, 0
	more := false
	for _, c := range cells(l) {
		start, end := pos, pos+c.w
		pos = end
		switch {
		case end <= from:
		case used >= width:
			more = true
		case start < from:
			out = append(out, cell{" ", Plain, 1})
			used++
		case used+c.w > width:
			out = append(out, cell{" ", Plain, 1})
			used++
			more = true
		default:
			out = append(out, c)
			used += c.w
		}
	}
	if more {
		for used >= width && len(out) > 0 {
			used -= out[len(out)-1].w
			out = out[:len(out)-1]
		}
		out = append(out, cell{marker, Dim, 1})
		used++
	}
	if from > 0 && len(out) > 0 {
		first := out[0]
		out[0] = cell{marker, Dim, 1}
		if first.w == 2 {
			out = append(out[:1], append([]cell{{" ", Plain, 1}}, out[1:]...)...)
		}
	}
	var res Line
	for _, c := range out {
		if n := len(res); n > 0 && res[n-1].Class == c.class {
			res[n-1].Text += c.text
		} else {
			res = append(res, Span{c.text, c.class})
		}
	}
	return res
}

// fit is s in exactly w cells: cut with the marker when too long, padded with
// spaces on the side align says when too short.
func fit(s string, w int, a Align, marker string) string {
	if over := cond.StringWidth(s); over > w {
		s = cond.Truncate(s, w, marker)
	}
	gap := w - cond.StringWidth(s)
	switch a {
	case AlignRight:
		return strings.Repeat(" ", gap) + s
	case AlignCenter:
		return strings.Repeat(" ", gap/2) + s + strings.Repeat(" ", gap-gap/2)
	}
	return s + strings.Repeat(" ", gap)
}
