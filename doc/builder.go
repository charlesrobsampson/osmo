package doc

import "slices"

// Builder joins documents into one, a titled section at a time. The zero Builder is
// empty and ready to use. It is the only way to put a Document together from other
// Documents, and the only mutable type of the package; it is not safe for
// concurrent use.
type Builder struct {
	d Document
}

// Section appends body as a level-1 section titled title. The title is a heading
// but not a word. Headings of body nest under it, one level deeper than they were
// (at most MaxHeadingLevel), and its words, sentences, paragraphs and blocks keep
// their order after everything already added. A nil body is an empty document, so
// only the heading is added. It returns the new heading's index
// and the span of body's words in the result.
func (b *Builder) Section(title string, body *Document) (heading int, words Span) {
	return b.add(1, title, body)
}

// Subsection appends body as a level-2 section titled title, nested under the
// latest level-1 section; headings of body go two levels deeper than they were (at
// most MaxHeadingLevel). Its words come after everything already added. Without a
// level-1 section yet it is added as one. Results are as for Section.
func (b *Builder) Subsection(title string, body *Document) (heading int, words Span) {
	return b.add(2, title, body)
}

func (b *Builder) add(level int, title string, body *Document) (heading int, words Span) {
	if body == nil {
		body = &Document{}
	}
	d := &b.d
	parent := -1
	if level == 2 {
		for i := len(d.headings) - 1; i >= 0; i-- {
			if d.headings[i].Level == 1 {
				parent = i
				break
			}
		}
		if parent < 0 {
			level = 1
		}
	}
	w, s, p := len(d.words), len(d.sentences), len(d.paragraphs)
	for _, word := range body.words {
		word.Sentence += s
		word.Paragraph += p
		d.words = append(d.words, word)
	}
	for _, sp := range body.sentences {
		d.sentences = append(d.sentences, Span{sp.Start + w, sp.End + w})
	}
	for _, sp := range body.paragraphs {
		d.paragraphs = append(d.paragraphs, Span{sp.Start + w, sp.End + w})
	}
	for _, bl := range body.blocks {
		bl.Pos += w
		d.blocks = append(d.blocks, bl)
	}

	heading = len(d.headings)
	d.headings = append(d.headings, Heading{Level: level, Title: title, Pos: w, Parent: parent})
	// The cap can make two levels equal, so parents are found again here instead of copied.
	open := []int{heading}
	if parent >= 0 {
		open = []int{parent, heading}
	}
	for _, h := range body.headings {
		h.Level = min(h.Level+level, MaxHeadingLevel)
		h.Pos += w
		for d.headings[open[len(open)-1]].Level >= h.Level {
			open = open[:len(open)-1]
		}
		h.Parent = open[len(open)-1]
		open = append(open, len(d.headings))
		d.headings = append(d.headings, h)
	}
	return heading, Span{Start: w, End: len(d.words)}
}

// Clone returns a Builder holding the same sections, sharing nothing with b.
func (b *Builder) Clone() *Builder {
	return &Builder{Document{
		words:      slices.Clone(b.d.words),
		sentences:  slices.Clone(b.d.sentences),
		paragraphs: slices.Clone(b.d.paragraphs),
		headings:   slices.Clone(b.d.headings),
		blocks:     slices.Clone(b.d.blocks),
	}}
}

// Build returns the document and empties the Builder, so the document cannot be
// changed through it afterwards.
func (b *Builder) Build() *Document {
	d := b.d
	b.d = Document{}
	return &d
}
