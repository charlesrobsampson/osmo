// Package doc is the document model (words with positions, sentences, paragraphs,
// headings and blocks) and the plain text and Markdown parsers that build it.
//
// Words are runs of non-whitespace, so punctuation, quotes and URLs stay attached.
// An em-dash joined to words with no spaces ends its word ("wait—what" is
// "wait—" and "what"). A blank line starts a new paragraph. A sentence ends at
// . ! ? or an ellipsis, unless the word is an abbreviation or an initial, or
// the next word starts lowercase; a paragraph always ends its last sentence.
//
// A URL is a word like any other, so one that ends in a period ends its sentence
// ("see https://a.b/c." closes the sentence) unless the next word starts lowercase.
//
// Known limitation: an initialism is told from an abbreviation only by its shape.
// "J.R.R." and "U.S." look the same (single letters each followed by a period), so
// both count as initials and neither ends a sentence by itself. That is right for
// "J.R.R. Tolkien" and wrong when "U.S." closes a sentence and a capitalised word
// follows ("He left the U.S. Then he wrote."): the two sentences run together.
//
// Markdown adds headings (a tree by level) and blocks (tables, code, images and
// diagrams). A block holds no words; it sits between two words, or at either end.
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

// Heading is a Markdown heading. Pos is the position of its first word (the title
// is part of the word stream); a heading with no words has the position of the
// next word. Parent is the index in Document.Headings of the nearest earlier
// heading with a lower level, or -1 for a top-level heading.
type Heading struct {
	Level  int // 1 to 6
	Title  string
	Pos    int
	Parent int
}

// BlockKind says what a Block is.
type BlockKind string

const (
	BlockTable   BlockKind = "table"
	BlockCode    BlockKind = "code"
	BlockImage   BlockKind = "image"
	BlockDiagram BlockKind = "diagram" // a fenced mermaid, plantuml or dot block
)

// Block is something shown whole instead of word by word. Pos is the position of
// the word it comes before (WordCount for a block after the last word), and it is
// always at a paragraph boundary. Lang is the first word of a fence's info string.
// Raw is the source: the body without the fence lines for code and diagrams, the
// source lines for a table, and the image in the form ![alt](src "title").
type Block struct {
	Kind BlockKind
	Lang string
	Pos  int
	Raw  string
}

// Document is a parsed text. Headings and Blocks are in position order and come
// only from Markdown.
type Document struct {
	Words      []Word
	Sentences  []Span
	Paragraphs []Span
	Headings   []Heading
	Blocks     []Block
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
