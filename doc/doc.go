// Package doc turns text into a read-only document that a program can navigate:
// words with positions, sentences, paragraphs, headings with levels and parents,
// and marked blocks (table, code, image, diagram). It reads plain text and
// Markdown, from bytes (ParseText, ParseMarkdown), from any reader (Read) or from a
// file (Load), reads JSON (ParseJSON) and EPUB books (ParseEPUB, with the standard
// library alone) as section trees, and refuses input that is not text or a book or
// is over MaxSize. Detect and
// UnsupportedKind tell what a file is from its name and its first bytes. Package
// doc/convo reads agent conversations into the same kind of document.
//
// A Document never changes after it is returned, so it can be shared between
// goroutines. Builder is the one way to join documents, and Growing hands out
// Documents of a text that is still arriving, one snapshot at a time. The package never writes
// to the terminal and never reads the environment or the home directory. What is
// public and stable is stated in docs/api.md.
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

import (
	"iter"
	"slices"
)

// Word is one word to show. Its position is its index in the document. New fields
// may be added, so build a Word with field names.
type Word struct {
	Text      string
	Sentence  int  // index of its sentence
	Paragraph int  // index of its paragraph
	Code      bool // some of its text came from an inline code span; fenced code is a Block
}

// Span is a run of words: positions Start up to, not including, End.
type Span struct {
	Start, End int
}

// Heading is a Markdown heading. Pos is the position of its first word (the title
// is part of the word stream); a heading with no words has the position of the
// next word. Parent is the heading index of the nearest earlier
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

// MaxHeadingLevel is the deepest heading level, Markdown's h6.
const MaxHeadingLevel = 6

// Document is a parsed text. It is read-only: a Document never changes after it is
// returned, so it may be shared between goroutines. Headings and blocks come only
// from Markdown and from conversations, and are in position order.
type Document struct {
	words      []Word
	sentences  []Span
	paragraphs []Span
	headings   []Heading
	blocks     []Block
	note       string
	title      string
	author     string
	open       bool
}

// Note is a remark about how the input was read that a reader should show once,
// such as a fallback to plain text. It is empty when there is nothing to say.
func (d *Document) Note() string { return d.note }

// Title is the title in the metadata of a book, or "" for any other input.
func (d *Document) Title() string { return d.title }

// Author is the creators in the metadata of a book, joined with ", ", or "" for
// any other input.
func (d *Document) Author() string { return d.author }

// Open is true for a snapshot of a Growing document that is not closed yet: more
// words may come, so the end of its words is not the end of the text. It is
// false for every other document.
func (d *Document) Open() bool { return d.open }

func (d *Document) WordCount() int      { return len(d.words) }
func (d *Document) SentenceCount() int  { return len(d.sentences) }
func (d *Document) ParagraphCount() int { return len(d.paragraphs) }
func (d *Document) HeadingCount() int   { return len(d.headings) }
func (d *Document) BlockCount() int     { return len(d.blocks) }

// Word returns the word at pos.
func (d *Document) Word(pos int) (Word, bool) {
	if pos < 0 || pos >= len(d.words) {
		return Word{}, false
	}
	return d.words[pos], true
}

// WordText returns the text of the word at pos, or "" when there is none.
func (d *Document) WordText(pos int) string {
	w, _ := d.Word(pos)
	return w.Text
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
	if i < 0 || i >= len(d.sentences) {
		return Span{}, false
	}
	return d.sentences[i], true
}

// Paragraph returns the span of paragraph i.
func (d *Document) Paragraph(i int) (Span, bool) {
	if i < 0 || i >= len(d.paragraphs) {
		return Span{}, false
	}
	return d.paragraphs[i], true
}

// Heading returns heading i.
func (d *Document) Heading(i int) (Heading, bool) {
	if i < 0 || i >= len(d.headings) {
		return Heading{}, false
	}
	return d.headings[i], true
}

// Block returns block i.
func (d *Document) Block(i int) (Block, bool) {
	if i < 0 || i >= len(d.blocks) {
		return Block{}, false
	}
	return d.blocks[i], true
}

// Words walks the words in order with their positions.
func (d *Document) Words() iter.Seq2[int, Word] { return slices.All(d.words) }

// Sentences walks the sentence spans in order.
func (d *Document) Sentences() iter.Seq2[int, Span] { return slices.All(d.sentences) }

// Paragraphs walks the paragraph spans in order.
func (d *Document) Paragraphs() iter.Seq2[int, Span] { return slices.All(d.paragraphs) }

// Headings walks the headings in order.
func (d *Document) Headings() iter.Seq2[int, Heading] { return slices.All(d.headings) }

// Blocks walks the blocks in order.
func (d *Document) Blocks() iter.Seq2[int, Block] { return slices.All(d.blocks) }
