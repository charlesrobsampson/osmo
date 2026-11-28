package cells

import (
	"strings"
	"unicode"

	"github.com/mattn/go-runewidth"
)

// Part is a piece of a long token: Text is token[Start:End].
type Part struct {
	Text       string
	Start, End int
}

// cond measures cells with ambiguous-width characters counted as narrow, as the
// renderer does, so a part that fits here fits on the screen.
var cond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	return c
}()

// Width is the number of terminal cells s takes.
func Width(s string) int { return cond.StringWidth(s) }

// Parts splits a long token so it can be read piece by piece. A token is long
// when it is wider than limit cells or has two or more runs of / _ - . between
// letters (a ":" before "//" belongs to the run, so "https://" is one run). A
// token with a single run that fits, such as "and/or", is not long: ordinary
// words are never split. A long token is cut after each run, and a piece still
// wider than limit is cut into equal chunks that never separate a character from
// its combining marks. The parts are contiguous and cover the token. A token that
// is not long, or a limit of 0 or less, gives one part.
func Parts(token string, limit int) []Part {
	whole := []Part{{Text: token, Start: 0, End: len(token)}}
	if limit <= 0 {
		return whole
	}
	// A cell is at most a rune and a rune at least a byte: a token of at most limit
	// bytes fits, and with fewer than two separator bytes it has fewer than two runs.
	// Most words end here without allocating.
	if len(token) <= limit && strings.Count(token, "/")+strings.Count(token, "_")+strings.Count(token, "-")+strings.Count(token, ".") < 2 {
		return whole
	}
	cuts := separatorCuts(token)
	if len(cuts) < 2 && cond.StringWidth(token) <= limit {
		return whole
	}
	var parts []Part
	start := 0
	for _, end := range append(cuts, len(token)) {
		if end > start {
			parts = append(parts, chunks(token, start, end, limit)...)
			start = end
		}
	}
	return parts
}

// separatorCuts returns the byte offset after each separator run that has a
// letter on both sides.
func separatorCuts(token string) []int {
	runes := []rune(token)
	offsets := make([]int, len(runes)+1)
	for i, r := range runes {
		offsets[i+1] = offsets[i] + len(string(r))
	}
	var cuts []int
	for i := 1; i < len(runes)-1; i++ {
		if !unicode.IsLetter(runes[i-1]) || !strings.ContainsRune("/_-.:", runes[i]) {
			continue
		}
		j := i
		for j < len(runes) && strings.ContainsRune("/_-.:", runes[j]) {
			j++
		}
		run := string(runes[i:j])
		if j < len(runes) && unicode.IsLetter(runes[j]) && (!strings.Contains(run, ":") || strings.Contains(run, "/")) {
			cuts = append(cuts, offsets[j])
		}
		i = j
	}
	return cuts
}

// chunks cuts token[start:end] into pieces of at most limit cells, as even as
// the characters allow: a piece is cut once it reaches the target, so a wide
// character may take it over by less than its own width. A single character wider than limit gets a piece of its own.
func chunks(token string, start, end, limit int) []Part {
	text := token[start:end]
	total := cond.StringWidth(text)
	if total <= limit {
		return []Part{{Text: text, Start: start, End: end}}
	}
	n := (total + limit - 1) / limit
	target := (total + n - 1) / n

	var parts []Part
	from, used := 0, 0
	for i, r := range text {
		if unicode.IsMark(r) || cond.RuneWidth(r) == 0 {
			continue // belongs to the character before it
		}
		w := cond.RuneWidth(r)
		if used > 0 && (used >= target || used+w > limit) {
			parts = append(parts, Part{Text: text[from:i], Start: start + from, End: start + i})
			from, used = i, 0
		}
		used += w
	}
	return append(parts, Part{Text: text[from:], Start: start + from, End: end})
}
