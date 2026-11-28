package timing

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/charlesrobsampson/osmo/doc"
	"github.com/charlesrobsampson/osmo/internal/cells"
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
// ignored), and ClauseMult for a word ending in a semicolon or colon and for a
// token that is just "·". A clause is never paused less than a comma, so a
// ClauseMult of 1 leaves the comma pause on semicolons and colons.
//
// A sentence of more than LongSentenceWords words is never left unbroken: when
// 25 words pass with no pause, the 25th is shown for the midpoint between 1 and
// ClauseMult. LongSentenceWords 0, or a ClauseMult of 1, turns this off. A word
// of LongWordLen letters or digits or more is also multiplied by
// LongWordMult. Multipliers below 1 count as 1. LongWordLen 0 turns the long
// word delay off.
//
// PartLen is the width in cells that splits a long token (see cells.Parts) into parts
// that are shown one after the other, each for a word's time scaled by its width
// over partRefCells and never under half a word. The pause of the token falls on
// its last part, and LongWordMult is not applied on top. 0 shows every token whole.
//
// BlockEstimate is the time allowed for each table, code, image or diagram block
// in the time left; the reader does not wait on blocks by itself.
type Config struct {
	WPM           int
	CommaMult     float64
	ClauseMult    float64
	SentenceMult  float64
	ParagraphMult float64
	LongWordLen   int
	LongWordMult  float64
	PartLen       int
	BlockEstimate time.Duration

	LongSentenceWords int
}

// DefaultConfig is where the multipliers start: author choices, not measured ones.
func DefaultConfig() Config {
	return Config{
		WPM:           300,
		CommaMult:     1.5,
		ClauseMult:    1.75,
		SentenceMult:  2,
		ParagraphMult: 3,
		LongWordLen:   9,
		LongWordMult:  1.3,
		BlockEstimate: 10 * time.Second,

		LongSentenceWords: 40,
	}
}

// normalize returns c with every field in its allowed range.
func (c Config) normalize() Config {
	c.WPM = min(max(c.WPM, MinWPM), MaxWPM)
	c.CommaMult = clampMult(c.CommaMult)
	c.ClauseMult = clampMult(c.ClauseMult)
	c.LongSentenceWords = max(c.LongSentenceWords, 0)
	c.SentenceMult = clampMult(c.SentenceMult)
	c.ParagraphMult = clampMult(c.ParagraphMult)
	c.LongWordMult = clampMult(c.LongWordMult)
	c.LongWordLen = max(c.LongWordLen, 0)
	c.PartLen = max(c.PartLen, 0)
	c.BlockEstimate = max(c.BlockEstimate, 0)
	return c
}

func clampMult(m float64) float64 {
	if !(m >= 1) { // also catches NaN
		return 1
	}
	return math.Min(m, maxMult)
}

// partRefCells is the width of an average word with its space; a part of this
// many cells takes a word's time.
const partRefCells = 6

// minPartMult is the least a part is shown, as a share of a word.
const minPartMult = 0.5

// runOnWords is how many words may pass in a long sentence before a pause is added.
const runOnWords = 25

// pauses is the multiplier for every word: the clause, sentence or paragraph end,
// or the run-on break in a long sentence. One pass, because a run-on break
// depends on where the last pause fell.
func (c Config) pauses(d *doc.Document) []float64 {
	out := make([]float64, d.WordCount())
	runOn := 1 + (c.ClauseMult-1)/2
	since := 0 // words since the last pause or the start of the sentence
	for i := range out {
		w, _ := d.Word(i)
		sp, _ := d.Sentence(w.Sentence)
		if i == sp.Start {
			since = 0
		}
		since++
		out[i] = c.punctuationPause(d, i)
		if out[i] > 1 {
			since = 0
		} else if since == runOnWords {
			if c.LongSentenceWords > 0 && c.ClauseMult > 1 && sp.End-sp.Start > c.LongSentenceWords {
				out[i] = runOn
			}
			since = 0
		}
	}
	return out
}

// punctuationPause is the multiplier the punctuation at pos asks for.
func (c Config) punctuationPause(d *doc.Document, pos int) float64 {
	w, _ := d.Word(pos)
	mult := 1.0
	if endsComma(w.Text) {
		mult = c.CommaMult
	}
	if endsClause(w.Text) {
		mult = math.Max(mult, c.ClauseMult)
	}
	if sp, ok := d.Sentence(w.Sentence); ok && sp.End-1 == pos {
		mult = math.Max(mult, c.SentenceMult)
	}
	if sp, ok := d.Paragraph(w.Paragraph); ok && sp.End-1 == pos {
		mult = math.Max(mult, c.ParagraphMult)
	}
	return mult
}

func (c Config) base() float64 { return float64(time.Minute) / float64(c.WPM) }

// delay is how long the word at pos is shown whole, given its pause. c must be
// normalized.
func (c Config) delay(d *doc.Document, pos int, pause float64) time.Duration {
	mult := pause
	if c.LongWordLen > 0 && wordLen(d.WordText(pos)) >= c.LongWordLen {
		mult *= c.LongWordMult
	}
	return time.Duration(math.Round(c.base() * mult))
}

// partDelays is how long each part of the word at pos is shown, or nil when the
// word is shown whole. c must be normalized.
func (c Config) partDelays(d *doc.Document, pos int, pause float64) []time.Duration {
	if c.PartLen <= 0 {
		return nil
	}
	parts := cells.Parts(d.WordText(pos), c.PartLen)
	if len(parts) < 2 {
		return nil
	}
	delays := make([]time.Duration, len(parts))
	for i, p := range parts {
		mult := math.Max(minPartMult, float64(cells.Width(p.Text))/partRefCells)
		if i == len(parts)-1 {
			mult *= pause
		}
		delays[i] = time.Duration(math.Round(c.base() * mult))
	}
	return delays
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

// endsClause reports whether a word ends a clause: a semicolon, a colon, or the
// separator "·" standing alone.
func endsClause(s string) bool {
	if s == "·" {
		return true
	}
	s = strings.TrimRightFunc(s, isCloser)
	return strings.HasSuffix(s, ";") || strings.HasSuffix(s, ":")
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
