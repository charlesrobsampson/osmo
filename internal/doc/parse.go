package doc

import (
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

const emDash = '—'

// ParseText reads r to the end and builds a Document from it. Invalid UTF-8 becomes
// U+FFFD; CRLF and CR line ends count as newlines.
func ParseText(r io.Reader) (*Document, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	s := strings.ToValidUTF8(string(raw), "�")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")

	d := &Document{}
	var lines []string // lines of the current paragraph
	flush := func() {
		if len(lines) == 0 {
			return
		}
		d.addParagraph(strings.Join(lines, "\n"))
		lines = lines[:0]
	}
	for _, line := range strings.Split(s, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return d, nil
}

// addParagraph appends one paragraph's words, then splits it into sentences.
func (d *Document) addParagraph(text string) {
	var texts []string
	for _, tok := range strings.Fields(text) {
		texts = append(texts, splitDashes(tok)...)
	}
	if len(texts) == 0 {
		return
	}
	para := len(d.Paragraphs)
	start := len(d.Words)
	sentStart := start
	for i, t := range texts {
		d.Words = append(d.Words, Word{Text: t, Sentence: len(d.Sentences), Paragraph: para})
		last := i == len(texts)-1
		if last || (endsSentence(t) && !startsLower(texts[i+1])) {
			d.Sentences = append(d.Sentences, Span{sentStart, len(d.Words)})
			sentStart = len(d.Words)
		}
	}
	d.Paragraphs = append(d.Paragraphs, Span{start, len(d.Words)})
}

// splitDashes cuts a token after each run of em-dashes that has text on both sides.
func splitDashes(tok string) []string {
	var out []string
	start, seenText := 0, false
	for i, r := range tok {
		if r != emDash {
			seenText = true
			continue
		}
		end := i + utf8.RuneLen(r)
		if seenText && end < len(tok) {
			next, _ := utf8.DecodeRuneInString(tok[end:])
			if next != emDash {
				out = append(out, tok[start:end])
				start, seenText = end, false
			}
		}
	}
	return append(out, tok[start:])
}

func isCloser(r rune) bool {
	return strings.ContainsRune(`"')]}*`+"”’»›", r)
}

func isOpener(r rune) bool {
	return strings.ContainsRune(`"'([{*`+"“‘«‹", r)
}

// endsSentence reports whether w ends in sentence punctuation that is not an
// abbreviation, an initial or a URL.
func endsSentence(w string) bool {
	core := strings.TrimRightFunc(w, isCloser)
	last, _ := utf8.DecodeLastRuneInString(core)
	switch last {
	case '!', '?', '…', '。', '！', '？', '‥':
		return true
	case '.':
	default:
		return false
	}
	bare := strings.TrimLeftFunc(core, isOpener)
	lower := strings.ToLower(bare)
	if abbreviations[lower] || isURL(lower) || isInitials(bare) {
		return false
	}
	return true
}

func isURL(lower string) bool {
	return strings.Contains(lower, "://") || strings.HasPrefix(lower, "www.") || strings.HasPrefix(lower, "mailto:")
}

// isInitials matches "J." and "J.R.R.": letters each followed by a period.
func isInitials(w string) bool {
	parts := strings.Split(w, ".")
	if len(parts) < 2 || parts[len(parts)-1] != "" {
		return false
	}
	for _, p := range parts[:len(parts)-1] {
		if utf8.RuneCountInString(p) != 1 {
			return false
		}
		if r, _ := utf8.DecodeRuneInString(p); !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

// startsLower reports whether the first letter or digit of w is a lowercase letter.
func startsLower(w string) bool {
	for _, r := range w {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.IsLower(r)
		}
	}
	return false
}
