package timing

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charlesrobsampson/osmo/internal/doc"
)

// Limits on the speed. Anything outside is clamped, never rejected.
const (
	MinWPM = 1
	MaxWPM = 2000

	maxMult = 100 // keeps a delay far from overflowing a Duration
)

// Config is how fast to read and how long to linger.
//
// A word is shown for the base delay (a minute divided by WPM) times a pause
// multiplier. The pause is the largest that applies: ParagraphMult for the last
// word of a paragraph, SentenceMult for the last word of a sentence (as the
// parser decided, so "Dr." does not count), CommaMult for a word ending in a
// comma, semicolon, colon or dash (closing quotes and brackets after it are
// ignored). A word of LongWordLen letters or digits or more is also multiplied by
// LongWordMult. Multipliers below 1 count as 1. LongWordLen 0 turns the long
// word delay off.
//
// BlockEstimate is the time allowed for each table, code, image or diagram block
// in the time left; the reader does not wait on blocks by itself.
type Config struct {
	WPM           int
	CommaMult     float64
	SentenceMult  float64
	ParagraphMult float64
	LongWordLen   int
	LongWordMult  float64
	BlockEstimate time.Duration
}

// DefaultConfig is where the multipliers start: author choices, not measured ones.
func DefaultConfig() Config {
	return Config{
		WPM:           300,
		CommaMult:     1.5,
		SentenceMult:  2,
		ParagraphMult: 3,
		LongWordLen:   9,
		LongWordMult:  1.3,
		BlockEstimate: 10 * time.Second,
	}
}

// normalize returns c with every field in its allowed range.
func (c Config) normalize() Config {
	c.WPM = min(max(c.WPM, MinWPM), MaxWPM)
	c.CommaMult = clampMult(c.CommaMult)
	c.SentenceMult = clampMult(c.SentenceMult)
	c.ParagraphMult = clampMult(c.ParagraphMult)
	c.LongWordMult = clampMult(c.LongWordMult)
	c.LongWordLen = max(c.LongWordLen, 0)
	c.BlockEstimate = max(c.BlockEstimate, 0)
	return c
}

func clampMult(m float64) float64 {
	if !(m >= 1) { // also catches NaN
		return 1
	}
	return math.Min(m, maxMult)
}

// delay is how long the word at pos is shown. c must be normalized.
func (c Config) delay(d *doc.Document, pos int) time.Duration {
	if pos < 0 || pos >= len(d.Words) {
		return 0
	}
	w := d.Words[pos]
	mult := 1.0
	if endsComma(w.Text) {
		mult = c.CommaMult
	}
	if w.Sentence >= 0 && w.Sentence < len(d.Sentences) && d.Sentences[w.Sentence].End-1 == pos {
		mult = math.Max(mult, c.SentenceMult)
	}
	if w.Paragraph >= 0 && w.Paragraph < len(d.Paragraphs) && d.Paragraphs[w.Paragraph].End-1 == pos {
		mult = math.Max(mult, c.ParagraphMult)
	}
	if c.LongWordLen > 0 && wordLen(w.Text) >= c.LongWordLen {
		mult *= c.LongWordMult
	}
	base := float64(time.Minute) / float64(c.WPM)
	return time.Duration(math.Round(base * mult))
}

// endsComma reports whether a word ends in a clause break.
func endsComma(s string) bool {
	s = strings.TrimRightFunc(s, isCloser)
	r, _ := utf8.DecodeLastRuneInString(s)
	switch r {
	case ',', ';', ':', '—', '–':
		return true
	}
	return false
}

func isCloser(r rune) bool { return strings.ContainsRune("\"')]}»”’›", r) }

// wordLen counts the letters and digits of a word, leaving punctuation out.
func wordLen(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
