package render

import (
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"
)

// cond measures cells with ambiguous-width characters counted as narrow, so the
// layout does not depend on the user's locale.
var cond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

const ellipsis = "…"

const zeroWidthJoiner = 0x200D

var hangulTrailingJamo = &unicode.RangeTable{R16: []unicode.Range16{
	{Lo: 0x1160, Hi: 0x11FF, Stride: 1},
	{Lo: 0xD7B0, Hi: 0xD7FF, Stride: 1},
}}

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

// joined reports for each rune whether it belongs to the character before it, so
// that a cut before it is never made. That holds for a combining mark, a zero-width
// or control rune (a zero-width space, a tab, a tag character), the Thai and Lao
// SARA AM, an emoji after a zero-width joiner,
// the second of a pair of regional indicators, a Hangul vowel or final jamo, and
// any rune that makes the character so far measure another width than its parts
// (a leading jamo and its syllable, an emoji skin tone). RuneWidth does not see
// those clusters, so a cut inside one would make the pieces add up to the wrong
// width. The jamo and the pairs are listed because their width adds up the same
// either way. One pass, and each width check only looks at the current character.
func joined(runes []rune) []bool {
	out := make([]bool, len(runes))
	start := 0
	for i := 1; i < len(runes); i++ {
		r, prev := runes[i], runes[i-1]
		switch {
		case unicode.IsMark(r), unicode.Is(unicode.Cf, r), r == 0x0E33, r == 0x0EB3, cond.RuneWidth(r) == 0, unicode.Is(hangulTrailingJamo, r),
			prev == zeroWidthJoiner && cond.RuneWidth(r) == 2,
			isRegionalIndicator(r) && i-start == 1 && isRegionalIndicator(prev):
			out[i] = true
		case r < 0x300 && prev < 0x300: // below U+0300 nothing joins
		default:
			out[i] = cond.StringWidth(string(runes[start:i+1])) != cond.StringWidth(string(runes[start:i]))+cond.RuneWidth(r)
		}
		if !out[i] {
			start = i
		}
	}
	return out
}

func isRegionalIndicator(r rune) bool { return r >= 0x1F1E6 && r <= 0x1F1FF }

// PivotIndex returns the rune index of the pivot letter of word, or 0 for an empty
// word. Punctuation and quotes around the word do not count toward its length;
// the pivot is picked from the letters and digits in between by length: 1 gives
// the first, 2 to 5 the second, 6 to 9 the third, 10 to 13 the fourth and 14 or
// more the fifth. A combining mark belongs to the letter before it, so the index
// always lands on a base character, and each wide character counts as one letter.
func PivotIndex(word string) int {
	runes := []rune(word)
	var starts []int // rune index of each character (a base rune plus its marks)
	joins := joined(runes)
	for i := range runes {
		if !joins[i] {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return 0
	}
	first, last := -1, -1
	for k, i := range starts {
		if r := runes[i]; unicode.IsLetter(r) || unicode.IsDigit(r) {
			if first < 0 {
				first = k
			}
			last = k
		}
	}
	if first < 0 { // no letters or digits: treat the whole word as the core
		first, last = 0, len(starts)-1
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
	return starts[first+off]
}

// Split cuts word into the text before the pivot character, the pivot character
// (with its combining marks) and the text after it.
func Split(word string) (before, pivot, after string) {
	if word == "" {
		return "", "", ""
	}
	runes := []rune(word)
	i := PivotIndex(word)
	joins := joined(runes)
	j := i + 1
	for j < len(runes) && joins[j] {
		j++
	}
	return string(runes[:i]), string(runes[i:j]), string(runes[j:])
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
	runes := []rune(s)
	room := w - cond.StringWidth(ellipsis)
	i := len(runes)
	used := 0
	for i > 0 {
		cw := cond.RuneWidth(runes[i-1])
		if used+cw > room {
			break
		}
		used += cw
		i--
	}
	// do not start on a combining mark whose base was cut off
	joins := joined(runes)
	for i > 0 && i < len(runes) && joins[i] {
		i++
	}
	return ellipsis + string(runes[i:])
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
