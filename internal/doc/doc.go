// Package doc is the document model (words with positions, sentences, paragraphs,
// headings and blocks) and the plain text and Markdown parsers that build it.
//
// Words are runs of non-whitespace, so punctuation, quotes and URLs stay attached.
// An em-dash joined to words with no spaces ends its word ("wait\u2014what" is
// "wait\u2014" and "what"). A blank line starts a new paragraph. A sentence ends at
// . ! ? or an ellipsis, unless the word is an abbreviation or an initial, or
// the next word starts lowercase (so an initialism like U.S. closing a sentence does
// not break, a known limitation); a paragraph always ends its last sentence.
package doc

// Word is one word to show. Its position is its index in Document.Words.
type Word struct {
	Text      string
	Sentence  int // index into Document.Sentences
	Paragraph int // index into Document.Paragraphs
}

// Span is a run of words: positions Start up to, not including, End.
type Span struct {
	Start, End int
}

// Document is a parsed text.
type Document struct {
	Words      []Word
	Sentences  []Span
	Paragraphs []Span
}

func (d *Document) WordCount() int      { return len(d.Words) }
func (d *Document) SentenceCount() int  { return len(d.Sentences) }
func (d *Document) ParagraphCount() int { return len(d.Paragraphs) }

// Word returns the word at pos.
func (d *Document) Word(pos int) (Word, bool) {
	if pos < 0 || pos >= len(d.Words) {
		return Word{}, false
	}
	return d.Words[pos], true
}

// SentenceOf returns the index of the sentence containing the word at pos.
func (d *Document) SentenceOf(pos int) (int, bool) {
	w, ok := d.Word(pos)
	return w.Sentence, ok
}

// ParagraphOf returns the index of the paragraph containing the word at pos.
func (d *Document) ParagraphOf(pos int) (int, bool) {
	w, ok := d.Word(pos)
	return w.Paragraph, ok
}

// Sentence returns the span of sentence i.
func (d *Document) Sentence(i int) (Span, bool) {
	if i < 0 || i >= len(d.Sentences) {
		return Span{}, false
	}
	return d.Sentences[i], true
}

// Paragraph returns the span of paragraph i.
func (d *Document) Paragraph(i int) (Span, bool) {
	if i < 0 || i >= len(d.Paragraphs) {
		return Span{}, false
	}
	return d.Paragraphs[i], true
}
