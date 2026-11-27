package render

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
	"github.com/rivo/uniseg"
)

// cond measures cells with ambiguous-width characters counted as narrow, so the
// layout does not depend on the user's locale.
var cond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

const ellipsis = "…"

// Style holds SGR parameters (for example "1;31") for the parts of a line. An empty
// field adds no escape codes, so the zero Style gives plain text with the same
// layout, which is the path for terminals without color.
type Style struct {
	Word    string // the word outside the pivot letter
	Pivot   string // the pivot letter
	Guide   string // the guide marks
	Context string // the words around the current one in ticker mode
}

func (s Style) wrap(sgr, text string) string {
	if sgr == "" || text == "" {
		return text
	}
	return "\x1b[" + sgr + "m" + text + "\x1b[0m"
}

// clusters cuts word into user-perceived characters, the only places a line may be
// cut. uniseg breaks around control and zero-width characters (a tab, a zero-width
// space), which draw nothing, so those stay with the character before.
func clusters(word string) []string {
	var out []string
	for rest, state := word, -1; rest != ""; {
		var c string
		c, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if len(out) > 0 && cond.StringWidth(c) == 0 {
			out[len(out)-1] += c
			continue
		}
		out = append(out, c)
	}
	return out
}

// PivotIndex returns the rune index of the pivot letter of word, or 0 for an empty
// word. Punctuation and quotes around the word do not count toward its length;
// the pivot is picked from the letters and digits in between by length: 1 gives
// the first, 2 to 5 the second, 6 to 9 the third, 10 to 13 the fourth and 14 or
// more the fifth. A cluster counts as one letter, so the index always lands on the
// start of a character.
func PivotIndex(word string) int {
	chars := clusters(word)
	return utf8.RuneCountInString(strings.Join(chars[:pivotChar(chars)], ""))
}

// pivotChar is the index in chars of the pivot character, 0 when there is none.
func pivotChar(chars []string) int {
	first, last := -1, -1
	for k, c := range chars {
		if r, _ := utf8.DecodeRuneInString(c); unicode.IsLetter(r) || unicode.IsDigit(r) {
			if first < 0 {
				first = k
			}
			last = k
		}
	}
	if first < 0 { // no letters or digits: treat the whole word as the core
		first, last = 0, len(chars)-1
	}
	if last < 0 {
		return 0
	}
	n := last - first + 1
	var off int
	switch {
	case n <= 1:
		off = 0
	case n <= 5:
		off = 1
	case n <= 9:
		off = 2
	case n <= 13:
		off = 3
	default:
		off = 4
	}
	return first + off
}

// Split cuts word into the text before the pivot character, the pivot character
// (with its combining marks) and the text after it.
func Split(word string) (before, pivot, after string) {
	b, p, a := splitChars(clusters(word))
	return strings.Join(b, ""), p, strings.Join(a, "")
}

// splitChars is Split on a word already cut into clusters.
func splitChars(chars []string) (before []string, pivot string, after []string) {
	if len(chars) == 0 {
		return nil, "", nil
	}
	i := pivotChar(chars)
	return chars[:i], chars[i], chars[i+1:]
}

// clipEnd keeps s within w cells, ending with an ellipsis when it had to cut.
func clipEnd(s string, w int) string {
	if cond.StringWidth(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	return cond.Truncate(s, w, ellipsis)
}

// clipStart keeps the last w cells of s, starting with an ellipsis when it had to cut.
func clipStart(s string, w int) string {
	if cond.StringWidth(s) <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	chars := clusters(s)
	room := w - cond.StringWidth(ellipsis)
	i := len(chars)
	used := 0
	for i > 0 {
		cw := cond.StringWidth(chars[i-1])
		if used+cw > room {
			break
		}
		used += cw
		i--
	}
	return ellipsis + strings.Join(chars[i:], "")
}

// PivotColumn is the cell column, counted from 0, where the pivot letter starts in
// a line of the given width. It does not depend on the word.
func PivotColumn(width int) int {
	if width < 0 {
		return 0
	}
	return width / 2
}

// Pivot returns the line for the pivot mode: word with its pivot letter starting
// on PivotColumn(width), padded to width cells. Text that does not fit on either
// side is cut with an ellipsis; the pivot never moves. A wide pivot letter that has
// fewer cells than it needs to the right of the column (an even width leaves it one)
// is drawn as a highlighted ellipsis in its place.
func Pivot(word string, width int, s Style) string {
	if width <= 0 {
		return ""
	}
	col := PivotColumn(width)
	before, pv, after := Split(word)
	before = clipStart(before, col)
	rest := width - col
	var line strings.Builder
	line.WriteString(strings.Repeat(" ", col-cond.StringWidth(before)))
	line.WriteString(s.wrap(s.Word, before))
	used := col
	if pv != "" && cond.StringWidth(pv) <= rest {
		line.WriteString(s.wrap(s.Pivot, pv))
		pw := cond.StringWidth(pv)
		rest -= pw
		used += pw
		after = clipEnd(after, rest)
		line.WriteString(s.wrap(s.Word, after))
		used += cond.StringWidth(after)
	} else if pv != "" {
		// A wide pivot letter does not fit in the cells right of the column. It stays
		// on the column as a highlighted ellipsis, so the pivot is still marked.
		line.WriteString(s.wrap(s.Pivot, ellipsis))
		used += cond.StringWidth(ellipsis)
	}
	line.WriteString(strings.Repeat(" ", width-used))
	return line.String()
}

// PivotLines returns the three lines of the pivot mode: a guide mark above the
// pivot column, the word line from Pivot, and a guide mark below. All are width
// cells wide.
func PivotLines(word string, width int, s Style) (top, mid, bottom string) {
	if width <= 0 {
		return "", "", ""
	}
	col := PivotColumn(width)
	mark := strings.Repeat(" ", col) + s.wrap(s.Guide, guide) + strings.Repeat(" ", width-col-1)
	return mark, Pivot(word, width, s), mark
}

// Center returns word centered in width cells. When the space left over is odd the
// extra cell goes on the right. A word wider than width is cut with an ellipsis.
func Center(word string, width int, s Style) string {
	if width <= 0 {
		return ""
	}
	word = clipEnd(word, width)
	gap := width - cond.StringWidth(word)
	left := gap / 2
	return strings.Repeat(" ", left) + s.wrap(s.Word, word) + strings.Repeat(" ", gap-left)
}
