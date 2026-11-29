package doc

import (
	"io"
	"slices"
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

// addHeading adds a heading and its title as the next paragraph. The parent is the
// nearest earlier heading with a lower level, found by climbing the parents.
func (d *Document) addHeading(level int, title string, code ...Span) {
	parent := len(d.headings) - 1
	for parent >= 0 && d.headings[parent].Level >= level {
		parent = d.headings[parent].Parent
	}
	d.headings = append(d.headings, Heading{
		Level: level, Title: strings.Join(strings.Fields(title), " "), Pos: len(d.words), Parent: parent,
	})
	d.addParagraph(title, code...)
}

// addParagraph appends one paragraph's words, then splits it into sentences. code
// holds the byte ranges of text that came from inline code spans; a word that
// overlaps one is marked Code.
func (d *Document) addParagraph(text string, code ...Span) {
	var texts []string
	var isCode []bool
	offset := 0
	for _, tok := range strings.Fields(text) {
		offset += strings.Index(text[offset:], tok)
		start := offset
		for _, part := range splitDashes(tok) {
			end := start + len(part)
			texts = append(texts, part)
			isCode = append(isCode, slices.ContainsFunc(code, func(c Span) bool { return c.Start < end && start < c.End }))
			start = end
		}
		offset += len(tok)
	}
	if len(texts) == 0 {
		return
	}
	para := len(d.paragraphs)
	start := len(d.words)
	sentStart := start
	for i, t := range texts {
		d.words = append(d.words, Word{Text: t, Sentence: len(d.sentences), Paragraph: para, Code: isCode[i]})
		last := i == len(texts)-1
		if last || (endsSentence(t) && !startsLower(texts[i+1])) {
			d.sentences = append(d.sentences, Span{sentStart, len(d.words)})
			sentStart = len(d.words)
		}
	}
	d.paragraphs = append(d.paragraphs, Span{start, len(d.words)})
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
// abbreviation or an initial.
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
	if abbreviations[lower] || isInitials(bare) {
		return false
	}
	return true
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
